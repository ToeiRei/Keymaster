// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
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
// A toolbar above the table offers the operations to the mouse, a search
// field and the filters; tab or / move into it, esc or tab out of it.
type List[R, C, U any, ID comparable] struct {
	cfg     *Config[R, C, U, ID]
	ops     []op
	table   *widget.Table[R]
	spinner *widget.Spinner
	loading bool
	ctx     *kit.Ctx
	// all loaded records; the table shows those passing search and filters
	all []R

	bar     *form.Form[map[string]any]
	buttons []*barButton
	search  *form.Text
	filters *form.Chips[*active[R]]
	onBar   bool
	// layout cache of the last render
	barShown, compact bool
}

// [List] implements [kit.Component]
var _ kit.Component = (*List[any, any, any, int])(nil)

// [List] implements [kit.Container]
var _ kit.Container = (*List[any, any, any, int])(nil)

// [List] implements [kit.FocusSetter]
var _ kit.FocusSetter = (*List[any, any, any, int])(nil)

// [List] implements [kit.Keyed]
var _ kit.Keyed = (*List[any, any, any, int])(nil)

// [List] implements [kit.Handler]
var _ kit.Handler = (*List[any, any, any, int])(nil)

// [List] implements [kit.Mounter]
var _ kit.Mounter = (*List[any, any, any, int])(nil)

// [List] implements [kit.Titled]
var _ kit.Titled = (*List[any, any, any, int])(nil)

// [List] implements [reloader]
var _ reloader = (*List[any, any, any, int])(nil)

// op is a list operation, offered as key and, with a label, as button.
type op struct {
	key   key.Binding
	label fmt.Stringer
	do    func(c *kit.Ctx) tea.Cmd
}

func New[R, C, U any, ID comparable](cfg *Config[R, C, U, ID]) *List[R, C, U, ID] {
	l := &List[R, C, U, ID]{cfg: cfg, table: widget.NewTable(cfg.Columns...), spinner: widget.NewSpinner(spinner.Points)}
	l.table.ID = func(r R) string { return fmt.Sprint(cfg.ID(r)) }
	l.ops = l.buildOps()
	l.bar = l.buildBar()
	// until the first render tells otherwise
	l.barShown = l.bar != nil
	return l
}

func (l *List[R, C, U, ID]) buildOps() []op {
	cfg := l.cfg
	var ops []op
	if cfg.Create != nil {
		ops = append(ops, op{keys.Create(), i18n.Text("crud.btn_create"), func(c *kit.Ctx) tea.Cmd {
			var preset C
			if cfg.Preset != nil {
				preset = cfg.Preset()
			}
			return l.openCreate(c, preset)
		}})
	}
	if cfg.Update != nil {
		ops = append(ops, op{keys.Edit(), i18n.Text("crud.btn_edit"), l.withSelected("crud.select_to_edit", l.openUpdate)})
	}
	if cfg.Create != nil && cfg.Duplicate != nil {
		ops = append(ops, op{keys.Duplicate(), i18n.Text("crud.btn_duplicate"), l.withSelected("crud.select_to_duplicate", func(c *kit.Ctx, r R) tea.Cmd {
			return l.openCreate(c, cfg.Duplicate(r))
		})})
	}
	if cfg.Delete != nil {
		ops = append(ops, op{keys.Delete(), i18n.Text("crud.delete"), l.withSelected("crud.select_to_delete", l.confirmDelete)})
	}
	ops = append(ops, op{keys.Reload(), nil, func(*kit.Ctx) tea.Cmd { return l.Reload() }})
	for _, a := range cfg.Actions {
		ops = append(ops, op{a.Key, a.Label, func(c *kit.Ctx) tea.Cmd { return a.Do(c, l.selected()) }})
	}
	return ops
}

type reloader interface{ Reload() tea.Cmd }

// Reload reloads the list c belongs to, e.g. from an [Action].
func Reload(c *kit.Ctx) tea.Cmd {
	if r, ok := kit.Nearest[reloader](c); ok {
		return r.Reload()
	}
	return nil
}

// Records returns all loaded records, filtered or not.
func (l *List[R, C, U, ID]) Records() []R { return l.all }

// Visible returns the records passing search and filters.
func (l *List[R, C, U, ID]) Visible() []R { return l.table.Items() }

// Selected returns the record under the cursor.
func (l *List[R, C, U, ID]) Selected() (R, bool) { return l.table.Current() }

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
	l.all = m.records
	l.refilter()
	return nil
}

func (l *List[R, C, U, ID]) leave(c *kit.Ctx) {
	if r, ok := kit.Nearest[*layout.Router](c); ok && r.Top() == kit.Component(l) {
		r.Pop()
	}
}

func (l *List[R, C, U, ID]) Children() []kit.Component {
	cs := []kit.Component{l.table}
	if l.bar != nil {
		cs = append(cs, l.bar)
	}
	if l.loading {
		cs = append(cs, l.spinner)
	}
	return cs
}

func (l *List[R, C, U, ID]) FocusedChild() kit.Component {
	if l.onBar && l.bar != nil {
		return l.bar
	}
	return l.table
}

func (l *List[R, C, U, ID]) FocusChild(child kit.Component) bool {
	switch {
	case l.bar != nil && child == kit.Component(l.bar):
		l.onBar = true
	case child == kit.Component(l.table):
		l.onBar = false
	default:
		return false
	}
	return true
}

func (l *List[R, C, U, ID]) Render(c *kit.Ctx, w, h int) string {
	var parts []string
	top := 0
	if l.bar != nil {
		l.barShown = l.layoutBar(w) && h > 4
		if l.barShown {
			bar := c.RenderAt(l.bar, 0, 0, w, max(2, h/3))
			parts = append(parts, bar)
			top = lipgloss.Height(bar)
			if h >= 10 {
				parts = append(parts, "")
				top++
			}
		}
	}
	if !l.barShown {
		l.onBar = false
	}
	if l.loading && len(l.all) == 0 {
		parts = append(parts, c.Render(l.spinner, 4, 1)+" "+c.Theme().Muted.Render(i18n.T("crud.loading", l.cfg.Plural)))
	} else {
		parts = append(parts, c.RenderAt(l.table, 0, top, w, h-top))
	}
	return strings.Join(parts, "\n")
}

func (l *List[R, C, U, ID]) selected() *R {
	if r, ok := l.table.Current(); ok {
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

func (l *List[R, C, U, ID]) toTable(*kit.Ctx) tea.Cmd { l.onBar = false; return nil }

func (l *List[R, C, U, ID]) Bindings(c *kit.Ctx) []kit.Binding {
	bs := make([]kit.Binding, 0, len(l.ops)+4)
	for _, o := range l.ops {
		bs = append(bs, kit.Binding{Key: o.key, Do: o.do})
	}
	switch {
	case l.onBar:
		bs = append(bs, kit.Binding{Key: keys.Back(), Do: l.toTable})
	case l.barShown:
		if l.search != nil {
			bs = append(bs, kit.Binding{Key: keys.Search(), Do: func(*kit.Ctx) tea.Cmd {
				l.onBar = true
				l.bar.FocusID("search")
				return nil
			}})
		}
		bs = append(bs,
			kit.Binding{Key: keys.Next(), Do: func(*kit.Ctx) tea.Cmd { l.onBar = true; l.bar.FocusFirst(); return nil }},
			kit.Binding{Key: keys.Prev(), Do: func(*kit.Ctx) tea.Cmd { l.onBar = true; l.bar.FocusLast(); return nil }, Hidden: true},
		)
	}
	// as the router's base page, leaving is up to the parent
	if r, ok := kit.Nearest[*layout.Router](c); ok && r.Depth() > 1 && !l.onBar {
		bs = append(bs, kit.Binding{Key: keys.Exit(), Do: func(c *kit.Ctx) tea.Cmd { l.leave(c); return nil }})
	}
	return bs
}

func (l *List[R, C, U, ID]) confirmDelete(c *kit.Ctx, r R) tea.Cmd {
	cfg := l.cfg
	choice.Open(c, i18n.Text("crud.confirm_delete", cfg.Singular),
		choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, ClickOutside: true},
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
