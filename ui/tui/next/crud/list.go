// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/next/popups/choice"
	"github.com/toeirei/keymaster/ui/tui/next/popups/message"
)

type loaded[R any] struct {
	records []R
	err     error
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
	l := &List[R, C, U, ID]{
		cfg:     cfg,
		table:   widget.NewTable(cfg.Columns...).ID(func(r R) string { return fmt.Sprint(cfg.ID(r)) }),
		spinner: widget.NewSpinner(spinner.Points),
	}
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
			return l.openCreate(c, l.preset())
		}})
	}
	if cfg.Update != nil {
		ops = append(ops, op{keys.Edit(), i18n.Text("crud.btn_edit"),
			l.withSelected("crud.select_to_edit", l.openUpdate)})
	}
	if cfg.Create != nil && cfg.Duplicate != nil {
		ops = append(ops, op{keys.Duplicate(), i18n.Text("crud.btn_duplicate"),
			l.withSelected("crud.select_to_duplicate", func(c *kit.Ctx, r R) tea.Cmd {
				return l.openCreate(c, cfg.Duplicate(r))
			})})
	}
	if cfg.Delete != nil {
		ops = append(ops, op{keys.Delete(), i18n.Text("crud.delete"),
			l.withSelected("crud.select_to_delete", l.confirmDelete)})
	}
	ops = append(ops, op{keys.Reload(), nil, func(*kit.Ctx) tea.Cmd { return l.Reload() }})
	for _, a := range cfg.Actions {
		ops = append(ops, op{a.Key, a.Label, func(c *kit.Ctx) tea.Cmd { return a.Do(c, l.selected()) }})
	}
	return ops
}

func (l *List[R, C, U, ID]) preset() C {
	if l.cfg.Preset == nil {
		var zero C
		return zero
	}
	return l.cfg.Preset()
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
		l.loadFailed(c, m.err)
		return nil
	}
	l.all = m.records
	l.refilter()
	return nil
}

func (l *List[R, C, U, ID]) loadFailed(c *kit.Ctx, err error) {
	choice.Open(c, i18n.Text("crud.error_loading", l.cfg.Plural, err.Error()),
		choice.Choice{Label: i18n.Text("crud.close"), Keys: []key.Binding{keys.Close()}, Do: func() tea.Cmd {
			l.leave(c)
			return nil
		}},
		choice.Choice{Label: i18n.Text("crud.reload"), Do: l.Reload},
	)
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
	l.barShown = l.bar != nil && l.layoutBar(w) && h > 4
	if l.barShown {
		bar := c.RenderAt(l.bar, 0, 0, w, max(2, h/3))
		// place it again at its drawn height, so it does not take the
		// table's clicks
		if bh := lipgloss.Height(bar); bh < max(2, h/3) {
			bar = c.RenderAt(l.bar, 0, 0, w, bh)
		}
		parts = append(parts, bar)
		top = lipgloss.Height(bar)
		if h >= 10 {
			parts = append(parts, "")
			top++
		}
	} else {
		l.onBar = false
	}
	if l.loading && len(l.all) == 0 {
		loading := c.Theme().Muted.Render(i18n.T("crud.loading", l.cfg.Plural))
		parts = append(parts, c.Render(l.spinner, 4, 1)+" "+loading)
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
		r, ok := l.table.Current()
		if !ok {
			message.Open(c, message.Info, i18n.Text(text, l.cfg.Singular), nil)
			return nil
		}
		return fn(c, r)
	}
}

func (l *List[R, C, U, ID]) toTable(*kit.Ctx) tea.Cmd { l.onBar = false; return nil }

// toBar moves into the toolbar, where focus picks the element.
func (l *List[R, C, U, ID]) toBar(focus func()) func(*kit.Ctx) tea.Cmd {
	return func(*kit.Ctx) tea.Cmd {
		l.onBar = true
		focus()
		return nil
	}
}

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
			bs = append(bs, kit.Binding{Key: keys.Search(), Do: l.toBar(func() { l.bar.FocusID("search") })})
		}
		bs = append(bs,
			kit.Binding{Key: keys.Next(), Do: l.toBar(l.bar.FocusFirst)},
			kit.Binding{Key: keys.Prev(), Do: l.toBar(l.bar.FocusLast), Hidden: true},
		)
	}
	// as the router's base page, leaving is up to the parent
	if r, ok := kit.Nearest[*layout.Router](c); ok && r.Depth() > 1 && !l.onBar {
		bs = append(bs, kit.Binding{Key: keys.Exit(), Do: func(c *kit.Ctx) tea.Cmd { l.leave(c); return nil }})
	}
	return bs
}
