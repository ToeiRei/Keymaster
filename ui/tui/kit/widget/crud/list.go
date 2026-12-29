// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
)

type loaded[R any] struct {
	records []R
	err     error
}

func (l *List[R, ID]) Title() string { return l.plural.String() }

func (l *List[R, ID]) Mount(c *kit.Ctx) tea.Cmd {
	l.ctx = c
	l.build()
	if l.local {
		l.setAll(l.all)
		return nil
	}
	return l.Reload()
}

// Reload loads the records again; a local list has nothing to load.
func (l *List[R, ID]) Reload() tea.Cmd {
	if l.ctx == nil || l.local {
		return nil
	}
	l.loading = true
	return l.ctx.Go(func(ctx context.Context) tea.Msg {
		records, err := l.list(ctx)
		return loaded[R]{records, err}
	})
}

func (l *List[R, ID]) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	if held, ok := msg.(heldMsg); ok {
		return held.show()
	}
	m, ok := msg.(loaded[R])
	if !ok {
		return nil
	}
	l.loading = false
	if m.err != nil {
		l.loadFailed(c, m.err)
		return nil
	}
	l.setAll(m.records)
	return nil
}

func (l *List[R, ID]) loadFailed(c *kit.Ctx, err error) {
	choice.Open(c, i18n.Text("crud.error_loading", l.plural, err.Error()),
		choice.Choice{Label: i18n.Text("crud.close"), Keys: []key.Binding{keys.Close()}, Do: func() tea.Cmd {
			l.leave(c)
			return nil
		}},
		choice.Choice{Label: i18n.Text("crud.reload"), Do: l.Reload},
	)
}

func (l *List[R, ID]) leave(c *kit.Ctx) {
	if r, ok := kit.Nearest[*layout.Router](c); ok && r.Top() == kit.Component(l) {
		r.Pop()
	}
}

func (l *List[R, ID]) Children() []kit.Component {
	l.build()
	cs := []kit.Component{l.table}
	if l.bar != nil {
		cs = append(cs, l.bar)
	}
	if l.row != nil {
		cs = append(cs, l.row)
	}
	if l.loading {
		cs = append(cs, l.spinner)
	}
	return cs
}

// area is the focused area; one that cannot take focus falls back to the
// table.
func (l *List[R, ID]) area() area {
	if l.reachable(l.focus) {
		return l.focus
	}
	return onTable
}

func (l *List[R, ID]) FocusedChild() kit.Component {
	switch l.area() {
	case onBar:
		return l.bar
	case onRow:
		return l.row
	}
	return l.table
}

func (l *List[R, ID]) FocusChild(child kit.Component) bool {
	switch {
	case l.bar != nil && child == kit.Component(l.bar):
		l.focus = onBar
	case l.row != nil && child == kit.Component(l.row):
		l.focus = onRow
	case child == kit.Component(l.table):
		l.focus = onTable
	default:
		return false
	}
	return true
}

func (l *List[R, ID]) Render(c *kit.Ctx, w, h int) string {
	l.build()
	// blank lines around the table when there is room
	gap := h >= 10
	top := l.renderBar(c, w, h, gap)
	topH := 0
	if top != "" {
		topH = lipgloss.Height(top)
	}
	bottom := l.renderRow(c, w, h, h-topH, gap)
	bottomH := 0
	if bottom != "" {
		bottomH = lipgloss.Height(bottom)
	}
	th := max(0, h-topH-bottomH)
	var body string
	if l.loading && len(l.all) == 0 {
		loading := c.Theme().Muted.Render(i18n.T("crud.loading", l.plural))
		body = c.Render(l.spinner, 4, 1) + " " + loading
	} else {
		body = c.RenderAt(l.table, 0, topH, w, th)
	}
	parts := []string{lipgloss.PlaceVertical(th, lipgloss.Top, body)}
	if top != "" {
		parts = append([]string{top}, parts...)
	}
	if bottom != "" {
		parts = append(parts, bottom)
	}
	return strings.Join(parts, "\n")
}

// renderBar draws the bar above the table, or "" when it is left out.
func (l *List[R, ID]) renderBar(c *kit.Ctx, w, h int, gap bool) string {
	l.barShown = l.bar != nil && h > 4 && l.barFits(w)
	if !l.barShown {
		return ""
	}
	bar := c.RenderAt(l.bar, 0, 0, w, max(2, h/3))
	// place it again at its drawn height, so it does not take the table's
	// clicks
	if bh := lipgloss.Height(bar); bh < max(2, h/3) {
		bar = c.RenderAt(l.bar, 0, 0, w, bh)
	}
	if gap {
		bar += "\n"
	}
	return bar
}

// renderRow draws the action row with the counter on the last of h lines, or
// the last two, only the counter when the row does not fit into the free lines, or "".
func (l *List[R, ID]) renderRow(c *kit.Ctx, w, h, free int, gap bool) string {
	count := l.counter()
	if count != "" {
		count = c.Theme().Muted.Render(count)
	}
	cw := ansi.StringWidth(count)
	if cw > 0 {
		cw++
	}
	n := l.rowLines(c, w-cw, free)
	l.rowShown = n > 0
	if !l.rowShown {
		if count == "" || free <= 3 {
			return ""
		}
		return lipgloss.PlaceHorizontal(w, lipgloss.Right, count)
	}
	// the counter on the left, the buttons right aligned beside it
	line := lipgloss.PlaceHorizontal(w-cw, lipgloss.Right, c.RenderAt(l.row, cw, h-n, w-cw, n))
	if count != "" {
		line = lipgloss.JoinHorizontal(lipgloss.Bottom, count+" ", line)
	}
	if gap {
		line = "\n" + line
	}
	return line
}

func (l *List[R, ID]) Bindings(c *kit.Ctx) []kit.Binding {
	l.build()
	bs := make([]kit.Binding, 0, len(l.ops)+4)
	for _, a := range l.ops {
		if l.enabled(a) && !a.menu {
			bs = append(bs, kit.Binding{Key: a.key, Do: l.run(a)})
		}
	}
	if l.area() != onTable {
		bs = append(bs, kit.Binding{Key: keys.Back(), Do: l.toTable})
	} else {
		if l.search != nil && l.barShown {
			bs = append(bs, kit.Binding{Key: keys.Search(), Do: func(*kit.Ctx) tea.Cmd {
				l.focus = onBar
				l.bar.FocusID("search")
				return nil
			}})
		}
		if l.reachable(onBar) || l.reachable(onRow) {
			bs = append(bs,
				kit.Binding{Key: keys.Next(), Do: func(*kit.Ctx) tea.Cmd { l.next(onTable); return nil }},
				kit.Binding{Key: keys.Prev(), Do: func(*kit.Ctx) tea.Cmd { l.prev(onTable); return nil }, Hidden: true},
			)
		}
	}
	// as the router's base page, or inside another page, leaving is up to the parent
	if r, ok := kit.Nearest[*layout.Router](c); ok && r.Depth() > 1 && r.Top() == kit.Component(l) && l.area() == onTable {
		bs = append(bs, kit.Binding{Key: keys.Exit(), Do: func(c *kit.Ctx) tea.Cmd { l.leave(c); return nil }})
	}
	return bs
}
