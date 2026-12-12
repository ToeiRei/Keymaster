// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"context"
	"fmt"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/next/popups/choice"
	"github.com/toeirei/keymaster/ui/tui/next/popups/progress"
)

type saved[R any] struct {
	record R
	err    error
}

func (l *List[R, C, U, ID]) openCreate(c *kit.Ctx, preset C) tea.Cmd {
	cfg := l.cfg
	f := form.New[C](formParts(cfg.CreateRows(), i18n.Text("crud.btn_create"), keys.SaveCreate())...).
		SetInitial(preset)
	return push(l, c, f, cfg.Create, "crud.creating", "crud.error_creating", l.created)
}

func (l *List[R, C, U, ID]) openUpdate(c *kit.Ctx, r R) tea.Cmd {
	cfg := l.cfg
	f := form.New[U](formParts(cfg.UpdateRows(), i18n.Text("crud.btn_save"), keys.Save())...).
		SetInitial(cfg.ToUpdate(r))
	update := func(ctx context.Context, data U) (R, error) { return cfg.Update(ctx, cfg.ID(r), data) }
	return push(l, c, f, update, "crud.updating", "crud.error_updating", l.updated)
}

// formParts appends the reset, cancel and submit buttons to rows.
func formParts(rows []form.Part, submit fmt.Stringer, submitKey key.Binding) []form.Part {
	return append(rows, form.Row(
		form.NewButton(i18n.Text("crud.btn_reset"), form.Do(form.Reset)),
		form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
		form.NewButton(submit, form.Do(form.Submit), submitKey),
	))
}

// push shows f as a page; submitting saves in a progress popup, then pops the
// page and hands the record to done.
func push[R, C, U, T any, ID comparable](
	l *List[R, C, U, ID], c *kit.Ctx, f *form.Form[T],
	save func(context.Context, T) (R, error), busy, failure string, done func(R) tea.Cmd,
) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	singular := l.cfg.Singular
	p := &Page{l.cfg.Plural, f}
	leave := func() {
		if router.Top() == kit.Component(p) {
			router.Pop()
		}
	}
	f.DiscardGuard(DiscardGuard).
		OnCancel(func(*kit.Ctx) tea.Cmd { leave(); return nil }).
		OnSubmit(func(c *kit.Ctx, data T, err error) tea.Cmd {
			if err != nil {
				return failed(c, err, failure, singular)
			}
			work := func(ctx context.Context, _ progress.Report) saved[R] {
				r, err := save(ctx, data)
				return saved[R]{r, err}
			}
			progress.New(progress.Spinner, i18n.Text(busy, singular), work).
				Cancellable().
				Open(c, func(s saved[R]) tea.Cmd {
					if s.err != nil {
						return failed(c, s.err, failure, singular)
					}
					leave()
					return done(s.record)
				})
			return nil
		})
	router.Push(p)
	return nil
}

func (l *List[R, C, U, ID]) confirmDelete(c *kit.Ctx, r R) tea.Cmd {
	choice.Open(c, i18n.Text("crud.confirm_delete", l.cfg.Singular),
		keep(),
		choice.Choice{Label: i18n.Text("crud.delete"), Do: func() tea.Cmd { return l.delete(c, l.cfg.ID(r)) }},
	)
	return nil
}

func (l *List[R, C, U, ID]) delete(c *kit.Ctx, id ID) tea.Cmd {
	cfg := l.cfg
	work := func(ctx context.Context, _ progress.Report) error { return cfg.Delete(ctx, id) }
	progress.New(progress.Spinner, i18n.Text("crud.deleting", cfg.Singular), work).
		Cancellable().
		Open(c, func(err error) tea.Cmd {
			if err != nil {
				return failed(c, err, "crud.error_deleting", cfg.Singular)
			}
			return l.changed(func(rows []R) []R {
				return slices.DeleteFunc(rows, func(r R) bool { return cfg.ID(r) == id })
			})
		})
	return nil
}

// changed applies a local patch, or reloads if configured so.
func (l *List[R, C, U, ID]) changed(patch func([]R) []R) tea.Cmd {
	if l.cfg.ReloadAfterChange {
		return l.Reload()
	}
	l.all = patch(slices.Clone(l.all))
	l.refilter()
	return nil
}

func (l *List[R, C, U, ID]) created(r R) tea.Cmd {
	cmd := l.changed(func(rows []R) []R { return append(rows, r) })
	l.selectID(l.cfg.ID(r))
	return cmd
}

func (l *List[R, C, U, ID]) updated(r R) tea.Cmd {
	id := l.cfg.ID(r)
	return l.changed(func(rows []R) []R {
		if i := slices.IndexFunc(rows, func(x R) bool { return l.cfg.ID(x) == id }); i >= 0 {
			rows[i] = r
		}
		return rows
	})
}

// Page is a create or edit page holding a form.
type Page struct {
	title fmt.Stringer
	form  kit.Component
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

func (p *Page) Title() string                      { return p.title.String() }
func (p *Page) Children() []kit.Component          { return []kit.Component{p.form} }
func (p *Page) FocusedChild() kit.Component        { return p.form }
func (p *Page) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(p.form, 0, 0, w, h) }
