// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

// host is what a create or edit page needs from its list.
type host[R any] struct {
	singular, plural fmt.Stringer
	done             func(R) tea.Cmd
}

func (l *List[R, ID]) host(done func(R) tea.Cmd) host[R] { return host[R]{l.singular, l.plural, done} }

// Creator opens the create page; build one with [CreateForm].
type Creator[R any] interface {
	open(c *kit.Ctx, h host[R], from *R) tea.Cmd
	duplicates() bool
}

// Create is a create page over form data C.
type Create[R, C any] struct {
	rows      func() []form.Part
	create    func(context.Context, C) (R, error)
	preset    func() C
	duplicate func(R) C
	confirm   func(C) fmt.Stringer
}

// [Create] implements [Creator]
var _ Creator[any] = (*Create[any, any])(nil)

// CreateForm is a create page with the form rows; create saves the data.
func CreateForm[R, C any](rows func() []form.Part, create func(ctx context.Context, data C) (R, error)) *Create[R, C] {
	return &Create[R, C]{rows: rows, create: create}
}

// Preset fills a new form; without it the form starts empty.
func (cr *Create[R, C]) Preset(fn func() C) *Create[R, C] { cr.preset = fn; return cr }

// Duplicate adds duplicating (key d): the form starts from the record.
func (cr *Create[R, C]) Duplicate(fn func(R) C) *Create[R, C] { cr.duplicate = fn; return cr }

// Confirm asks fn's question, if any, before saving, e.g. a warning about
// valid but doubtful data; the user saves anyway or goes back to the form.
func (cr *Create[R, C]) Confirm(fn func(C) fmt.Stringer) *Create[R, C] { cr.confirm = fn; return cr }

func (cr *Create[R, C]) duplicates() bool { return cr.duplicate != nil }

func (cr *Create[R, C]) open(c *kit.Ctx, h host[R], from *R) tea.Cmd {
	var data C
	switch {
	case from != nil:
		data = cr.duplicate(*from)
	case cr.preset != nil:
		data = cr.preset()
	}
	f := form.New[C](formParts(cr.rows(), i18n.Text("crud.btn_create"), keys.SaveCreate())...).SetInitial(data)
	return push(c, h, f, cr.create, cr.confirm, "crud.creating", "crud.error_creating", func() {})
}

// Updater opens the edit page; build one with [UpdateForm].
type Updater[R any, ID comparable] interface {
	open(c *kit.Ctx, h host[R], r R, id ID) tea.Cmd
}

// Update is an edit page over form data U.
type Update[R, U any, ID comparable] struct {
	rows     func() []form.Part
	toUpdate func(R) U
	update   func(context.Context, ID, U) (R, error)
	info     func(R) []form.Part
	hold     Hold[R]
	opening  bool
}

// Hold reserves a record for an editor and returns it as it is now, with
// what ends the reservation; it also ends when ctx is done.
type Hold[R any] func(ctx context.Context, r R) (now R, release func(), err error)

// [Update] implements [Updater]
var _ Updater[any, int] = (*Update[any, any, int])(nil)

// UpdateForm is an edit page with the form rows, filled by toUpdate; update
// saves the data.
func UpdateForm[R, U any, ID comparable](
	rows func() []form.Part, toUpdate func(R) U, update func(ctx context.Context, id ID, data U) (R, error),
) *Update[R, U, ID] {
	return &Update[R, U, ID]{rows, toUpdate, update, nil, nil, false}
}

// Info adds read-only parts about the record below the form rows, built when
// the page opens, e.g. facts the record does not let the user edit.
func (up *Update[R, U, ID]) Info(fn func(R) []form.Part) *Update[R, U, ID] {
	up.info = fn
	return up
}

// Hold reserves the record with fn before its page opens, until it closes. If
// that fails, the error shows instead of the page.
func (up *Update[R, U, ID]) Hold(fn Hold[R]) *Update[R, U, ID] {
	up.hold = fn
	return up
}

func (up *Update[R, U, ID]) open(c *kit.Ctx, h host[R], r R, id ID) tea.Cmd {
	if up.hold == nil {
		return up.show(c, h, r, id, func() {})
	}
	if up.opening {
		return nil
	}
	up.opening = true
	return c.Go(func(ctx context.Context) tea.Msg {
		now, release, err := up.hold(ctx, r)
		return heldMsg{func() tea.Cmd {
			up.opening = false
			if err != nil {
				return failed(c, err, "crud.error_opening", h.singular)
			}
			return up.show(c, h, now, id, release)
		}}
	})
}

// heldMsg opens a page once its record is reserved.
type heldMsg struct{ show func() tea.Cmd }

func (up *Update[R, U, ID]) show(c *kit.Ctx, h host[R], r R, id ID, release func()) tea.Cmd {
	rows := up.rows()
	if up.info != nil {
		rows = append(rows, up.info(r)...)
	}
	f := form.New[U](formParts(rows, i18n.Text("crud.btn_save"), keys.Save())...).SetInitial(up.toUpdate(r))
	save := func(ctx context.Context, data U) (R, error) { return up.update(ctx, id, data) }
	return push(c, h, f, save, nil, "crud.updating", "crud.error_updating", release)
}

// ManyForm is a [Many] action that asks through a form popup titled label,
// with cancel and apply: rows builds the form for the records, or nil when
// there is nothing to ask; save applies the form data to them in a progress
// popup. done runs in the list's context after saving, e.g. [Reload].
func ManyForm[R, T any](
	label fmt.Stringer, k key.Binding, rows func(c *kit.Ctx, rs []R) []form.Part,
	save func(ctx context.Context, rs []R, data T) error, done func(c *kit.Ctx) tea.Cmd,
) Action[R] {
	return Many(label, k, func(c *kit.Ctx, rs []R) tea.Cmd {
		parts := rows(c, rs)
		if parts == nil {
			return nil
		}
		apply := func(pc *kit.Ctx, data T) tea.Cmd {
			work := func(ctx context.Context, _ progress.Report) error { return save(ctx, rs, data) }
			progress.New(progress.Spinner, i18n.Text("crud.applying", label), work).
				Cancellable().
				Open(pc, func(err error) tea.Cmd {
					if err != nil {
						return failed(pc, err, "crud.error_applying", label)
					}
					pc.Close()
					return done(c)
				})
			return nil
		}
		c.Open(popupForm(label, parts, i18n.Text("crud.btn_apply"), apply))
		return nil
	})
}

// formParts appends the reset, cancel and submit buttons to rows.
func formParts(rows []form.Part, submit fmt.Stringer, submitKey key.Binding) []form.Part {
	return append(rows, form.Row(
		form.NewButton(i18n.Text("crud.btn_reset"), form.Do(form.Reset)),
		form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
		form.NewButton(submit, form.Do(form.Submit), submitKey),
	))
}

type saved[R any] struct {
	record R
	err    error
}

// push shows f as a page; submitting asks confirm's question, if any, saves
// in a progress popup, then pops the page and hands the record to the list.
// closed runs when the page is gone.
func push[R, T any](
	c *kit.Ctx, h host[R], f *form.Form[T],
	save func(context.Context, T) (R, error), confirm func(T) fmt.Stringer, busy, failure string, closed func(),
) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		closed()
		return nil
	}
	p := &Page{h.plural, f, closed}
	leave := func() {
		if router.Top() == kit.Component(p) {
			router.Pop()
		}
	}
	f.DiscardGuard(DiscardGuard).
		OnCancel(func(*kit.Ctx) tea.Cmd { leave(); return nil }).
		OnSubmit(func(c *kit.Ctx, data T, err error) tea.Cmd {
			if err != nil {
				return failed(c, err, failure, h.singular)
			}
			work := func(ctx context.Context, _ progress.Report) saved[R] {
				r, err := save(ctx, data)
				return saved[R]{r, err}
			}
			run := func() tea.Cmd {
				progress.New(progress.Spinner, i18n.Text(busy, h.singular), work).
					Cancellable().
					Open(c, func(s saved[R]) tea.Cmd {
						if s.err != nil {
							return failed(c, s.err, failure, h.singular)
						}
						leave()
						return h.done(s.record)
					})
				return nil
			}
			if confirm != nil {
				if q := confirm(data); q != nil {
					choice.Open(c, q, keep(), choice.Choice{Label: i18n.Text("crud.btn_save_anyway"), Do: run})
					return nil
				}
			}
			return run()
		})
	router.Push(p)
	return nil
}

// Page is a create or edit page holding a form.
type Page struct {
	title  fmt.Stringer
	form   kit.Component
	closed func()
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

// [Page] implements [kit.Unmounter]
var _ kit.Unmounter = (*Page)(nil)

// Unmount implements [kit.Unmounter].
func (p *Page) Unmount(*kit.Ctx) { p.closed() }

func (p *Page) Title() string                      { return p.title.String() }
func (p *Page) Children() []kit.Component          { return []kit.Component{p.form} }
func (p *Page) FocusedChild() kit.Component        { return p.form }
func (p *Page) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(p.form, 0, 0, w, h) }

func (l *List[R, ID]) confirmDelete(c *kit.Ctx, rs []R) tea.Cmd {
	ids := make([]ID, len(rs))
	for i, r := range rs {
		ids[i] = l.id(r)
	}
	var question fmt.Stringer = i18n.Text("crud.confirm_delete", l.singular)
	if len(ids) > 1 {
		question = i18n.Text("crud.confirm_delete_many", len(ids), l.plural)
	}
	if l.delQuestion != nil {
		question = l.delQuestion(rs)
	}
	choice.Open(c, question,
		keep(),
		choice.Choice{Label: i18n.Text("crud.delete"), Do: func() tea.Cmd { return l.delete(c, ids) }},
	)
	return nil
}

// deleted are the ids that were deleted and the errors of the others.
type deleted[ID any] struct {
	ids []ID
	err error
}

func (l *List[R, ID]) delete(c *kit.Ctx, ids []ID) tea.Cmd {
	n := len(ids)
	mode, title := progress.Spinner, i18n.Text("crud.deleting", l.singular)
	if n > 1 {
		title = i18n.Text("crud.deleting_many", n, l.plural)
		if l.delMany == nil {
			mode = progress.Bar
		}
	}
	work := func(ctx context.Context, report progress.Report) deleted[ID] {
		if l.delMany != nil && (n > 1 || l.del == nil) {
			if err := l.delMany(ctx, ids); err != nil {
				return deleted[ID]{nil, err}
			}
			return deleted[ID]{ids, nil}
		}
		var done []ID
		var errs []error
		for i, id := range ids {
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				break
			}
			if err := l.del(ctx, id); err != nil {
				errs = append(errs, err)
			} else {
				done = append(done, id)
			}
			if n > 1 {
				report(progress.Progress{Percent: float64(i+1) / float64(n), Status: i18n.RawText(fmt.Sprintf("%d/%d", i+1, n))})
			}
		}
		return deleted[ID]{done, errors.Join(errs...)}
	}
	progress.New(mode, title, work).Cancellable().Open(c, func(d deleted[ID]) tea.Cmd {
		cmd := l.removed(d.ids)
		if d.err != nil {
			if n > 1 {
				failed(c, d.err, "crud.error_deleting_many", n-len(d.ids), n, l.plural)
			} else {
				failed(c, d.err, "crud.error_deleting", l.singular)
			}
		}
		return cmd
	})
	return nil
}

// patch applies a local change, or reloads if configured so.
func (l *List[R, ID]) patch(fn func([]R) []R) tea.Cmd {
	if l.reloadAfterChange {
		return l.Reload()
	}
	l.setAll(fn(slices.Clone(l.all)))
	return nil
}

func (l *List[R, ID]) removed(ids []ID) tea.Cmd {
	if len(ids) == 0 {
		return nil
	}
	return l.patch(func(rs []R) []R {
		return slices.DeleteFunc(rs, func(r R) bool { return slices.Contains(ids, l.id(r)) })
	})
}

func (l *List[R, ID]) created(r R) tea.Cmd {
	cmd := l.patch(func(rs []R) []R { return append(rs, r) })
	l.selectID(l.id(r))
	return cmd
}

func (l *List[R, ID]) updated(r R) tea.Cmd {
	id := l.id(r)
	return l.patch(func(rs []R) []R {
		if i := slices.IndexFunc(rs, func(x R) bool { return l.id(x) == id }); i >= 0 {
			rs[i] = r
		}
		return rs
	})
}

func (l *List[R, ID]) selectID(id ID) {
	if i := slices.IndexFunc(l.table.Items(), func(r R) bool { return l.id(r) == id }); i >= 0 {
		l.table.SetCursor(i)
	}
}
