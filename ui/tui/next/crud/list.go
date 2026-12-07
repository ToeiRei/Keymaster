// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"context"
	"fmt"
	"slices"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/form"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/ui/tui/next/popups/choice"
	"github.com/toeirei/keymaster/ui/tui/next/popups/message"
	"github.com/toeirei/keymaster/ui/tui/next/popups/progress"
)

type loaded[R any] struct {
	records []R
	err     error
}

type saved[R any] struct {
	record R
	err    error
}

// List is the list page. Push it on a router; create and edit pages are
// pushed on the same router and report back while the list stays mounted.
type List[R, C, U any, ID comparable] struct {
	cfg     *Config[R, C, U, ID]
	table   *widget.Table[R]
	spinner *widget.Spinner
	loading bool
	ctx     *kit.Ctx
}

func New[R, C, U any, ID comparable](cfg *Config[R, C, U, ID]) *List[R, C, U, ID] {
	return &List[R, C, U, ID]{cfg: cfg, table: widget.NewTable(cfg.Columns...), spinner: widget.NewSpinner(spinner.Points)}
}

type reloader interface{ Reload() tea.Cmd }

// Reload reloads the list c belongs to, e.g. from an [Action].
func Reload(c *kit.Ctx) tea.Cmd {
	if r, ok := kit.Nearest[reloader](c); ok {
		return r.Reload()
	}
	return nil
}

// Records returns the loaded records.
func (l *List[R, C, U, ID]) Records() []R { return l.table.Rows }

// Selected returns the record under the cursor.
func (l *List[R, C, U, ID]) Selected() (R, bool) { return l.table.Selected() }

func (l *List[R, C, U, ID]) Title() string { return l.cfg.Plural.String() }

func (l *List[R, C, U, ID]) Mount(c *kit.Ctx) tea.Cmd {
	l.ctx = c
	return l.Reload()
}

func (l *List[R, C, U, ID]) Reload() tea.Cmd {
	if l.ctx == nil {
		return nil
	}
	l.loading = true
	return l.ctx.Go(func(ctx context.Context) tea.Msg {
		records, err := l.cfg.List(ctx)
		return loaded[R]{records, err}
	})
}

func (l *List[R, C, U, ID]) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	m, ok := msg.(loaded[R])
	if !ok {
		return nil
	}
	l.loading = false
	if m.err != nil {
		choice.Open(c, i18n.Text("crud.error_loading", l.cfg.Plural, m.err.Error()),
			choice.Choice{Label: i18n.Text("crud.close"), Keys: []key.Binding{keys.Close()}, Do: func() tea.Cmd { l.leave(c); return nil }},
			choice.Choice{Label: i18n.Text("crud.reload"), Do: l.Reload},
		)
		return nil
	}
	l.table.SetRows(m.records)
	return nil
}

func (l *List[R, C, U, ID]) leave(c *kit.Ctx) {
	if r, ok := kit.Nearest[*layout.Router](c); ok && r.Top() == kit.Component(l) {
		r.Pop()
	}
}

func (l *List[R, C, U, ID]) Children() []kit.Component {
	if l.loading {
		return []kit.Component{l.table, l.spinner}
	}
	return []kit.Component{l.table}
}

func (l *List[R, C, U, ID]) FocusedChild() kit.Component { return l.table }

func (l *List[R, C, U, ID]) Render(c *kit.Ctx, w, h int) string {
	if l.loading && len(l.table.Rows) == 0 {
		return c.Render(l.spinner, 4, 1) + " " + c.Theme().Muted.Render(i18n.T("crud.loading", l.cfg.Plural))
	}
	return c.RenderAt(l.table, 0, 0, w, h)
}

func (l *List[R, C, U, ID]) selected() *R {
	if r, ok := l.table.Selected(); ok {
		return &r
	}
	return nil
}

// withSelected runs fn on the selected record or tells the user to pick one.
func (l *List[R, C, U, ID]) withSelected(text string, fn func(c *kit.Ctx, r R) tea.Cmd) func(c *kit.Ctx) tea.Cmd {
	return func(c *kit.Ctx) tea.Cmd {
		r := l.selected()
		if r == nil {
			message.Open(c, message.Info, i18n.Text(text, l.cfg.Singular), nil)
			return nil
		}
		return fn(c, *r)
	}
}

func (l *List[R, C, U, ID]) Bindings(c *kit.Ctx) []kit.Binding {
	cfg := l.cfg
	var bs []kit.Binding
	if cfg.Create != nil {
		bs = append(bs, kit.Binding{Key: keys.Create(), Do: func(c *kit.Ctx) tea.Cmd {
			var preset C
			if cfg.Preset != nil {
				preset = cfg.Preset()
			}
			return l.openCreate(c, preset)
		}})
	}
	if cfg.Update != nil {
		bs = append(bs, kit.Binding{Key: keys.Edit(), Do: l.withSelected("crud.select_to_edit", l.openUpdate)})
	}
	if cfg.Create != nil && cfg.Duplicate != nil {
		bs = append(bs, kit.Binding{Key: keys.Duplicate(), Do: l.withSelected("crud.select_to_duplicate", func(c *kit.Ctx, r R) tea.Cmd {
			return l.openCreate(c, cfg.Duplicate(r))
		})})
	}
	if cfg.Delete != nil {
		bs = append(bs, kit.Binding{Key: keys.Delete(), Do: l.withSelected("crud.select_to_delete", l.confirmDelete)})
	}
	bs = append(bs, kit.Binding{Key: keys.Reload(), Do: func(*kit.Ctx) tea.Cmd { return l.Reload() }})
	for _, a := range cfg.Actions {
		bs = append(bs, kit.Binding{Key: a.Key, Do: func(c *kit.Ctx) tea.Cmd { return a.Do(c, l.selected()) }})
	}
	// as the router's base page, leaving is up to the parent
	if r, ok := kit.Nearest[*layout.Router](c); ok && r.Depth() > 1 {
		bs = append(bs, kit.Binding{Key: keys.Exit(), Do: func(c *kit.Ctx) tea.Cmd { l.leave(c); return nil }})
	}
	return bs
}

func (l *List[R, C, U, ID]) confirmDelete(c *kit.Ctx, r R) tea.Cmd {
	cfg := l.cfg
	choice.Open(c, i18n.Text("crud.confirm_delete", cfg.Singular),
		choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, Dismiss: true},
		choice.Choice{Label: i18n.Text("crud.delete"), Do: func() tea.Cmd {
			progress.Open(c, progress.Spinner, i18n.Text("crud.deleting", cfg.Singular),
				func(ctx context.Context, _ progress.Report) error { return cfg.Delete(ctx, cfg.ID(r)) },
				func(err error) tea.Cmd {
					if err != nil {
						return failed(c, err, "crud.error_deleting", cfg.Singular)
					}
					return l.changed(func(rows []R) []R {
						return slices.DeleteFunc(rows, func(x R) bool { return cfg.ID(x) == cfg.ID(r) })
					})
				},
				progress.Cancellable(),
			)
			return nil
		}},
	)
	return nil
}

// changed applies a local patch, or reloads if configured so.
func (l *List[R, C, U, ID]) changed(patch func([]R) []R) tea.Cmd {
	if l.cfg.ReloadAfterChange {
		return l.Reload()
	}
	l.table.SetRows(patch(slices.Clone(l.table.Rows)))
	return nil
}

func (l *List[R, C, U, ID]) created(r R) tea.Cmd {
	if l.cfg.ReloadAfterChange {
		return l.Reload()
	}
	l.table.SetRows(append(slices.Clone(l.table.Rows), r))
	l.table.Cursor = len(l.table.Rows) - 1
	return nil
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

func (l *List[R, C, U, ID]) openCreate(c *kit.Ctx, preset C) tea.Cmd {
	cfg := l.cfg
	f := form.New[C](append(cfg.CreateRows(), form.Line(
		form.F("_reset", form.NewButton(i18n.Text("crud.btn_reset"), form.Do(form.Reset))),
		form.F("_cancel", form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel())),
		form.F("_create", form.NewButton(i18n.Text("crud.btn_create"), form.Do(form.Submit), keys.SaveCreate())),
	))...)
	f.SetInitial(preset)
	return push(l, c, f, func(ctx context.Context, data C) (R, error) { return cfg.Create(ctx, data) },
		"crud.creating", "crud.error_creating", l.created)
}

func (l *List[R, C, U, ID]) openUpdate(c *kit.Ctx, r R) tea.Cmd {
	cfg := l.cfg
	f := form.New[U](append(cfg.UpdateRows(), form.Line(
		form.F("_reset", form.NewButton(i18n.Text("crud.btn_reset"), form.Do(form.Reset))),
		form.F("_cancel", form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel())),
		form.F("_save", form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save())),
	))...)
	f.SetInitial(cfg.ToUpdate(r))
	return push(l, c, f, func(ctx context.Context, data U) (R, error) { return cfg.Update(ctx, cfg.ID(r), data) },
		"crud.updating", "crud.error_updating", l.updated)
}

// push shows f as a page; submitting saves in a progress popup, then pops the
// page and hands the record to done.
func push[R, C, U, T any, ID comparable](l *List[R, C, U, ID], c *kit.Ctx, f *form.Form[T], save func(context.Context, T) (R, error), busy, failure string, done func(R) tea.Cmd) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	p := &Page{title: l.cfg.Plural, form: f}
	leave := func() {
		if router.Top() == kit.Component(p) {
			router.Pop()
		}
	}
	f.DiscardGuard = DiscardGuard
	f.OnCancel = func(*kit.Ctx) tea.Cmd { leave(); return nil }
	f.OnSubmit = func(c *kit.Ctx, data T, err error) tea.Cmd {
		if err != nil {
			return failed(c, err, failure, l.cfg.Singular)
		}
		progress.Open(c, progress.Spinner, i18n.Text(busy, l.cfg.Singular),
			func(ctx context.Context, _ progress.Report) saved[R] {
				r, err := save(ctx, data)
				return saved[R]{r, err}
			},
			func(s saved[R]) tea.Cmd {
				if s.err != nil {
					return failed(c, s.err, failure, l.cfg.Singular)
				}
				leave()
				return done(s.record)
			},
			progress.Cancellable(),
		)
		return nil
	}
	router.Push(p)
	return nil
}

// Page is a create or edit page holding a form.
type Page struct {
	title fmt.Stringer
	form  kit.Component
}

func (p *Page) Title() string                      { return p.title.String() }
func (p *Page) Children() []kit.Component          { return []kit.Component{p.form} }
func (p *Page) FocusedChild() kit.Component        { return p.form }
func (p *Page) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(p.form, 0, 0, w, h) }
