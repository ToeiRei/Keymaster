// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// area is the part of the page that has focus.
type area int

const (
	onTable area = iota
	onBar
	onRow
)

// buildBar puts search, filters and the view button above the table; nil
// when there is none of them.
func (l *List[R, ID]) buildBar() {
	l.bar, l.search, l.filters, l.viewButton = nil, nil, nil, nil
	var elems []form.Element
	if l.searchable {
		l.search = form.NewText("search", nil).
			Placeholder(i18n.Text("crud.search_placeholder")).OnEnter(l.toTable).Width(16)
		elems = append(elems, l.search)
	}
	if len(l.filterKinds) > 0 {
		l.filters = form.NewChips("filters", nil, func(a *active[R]) string { return a.chip }, l.addFilter).
			AddLabel(i18n.Text("crud.add_filter")).Edit(l.editFilter)
		elems = append(elems, l.filters)
	}
	if l.hasView() {
		l.viewButton = form.NewButton(i18n.Text("crud.btn_view"), func(c *kit.Ctx) tea.Cmd {
			l.focus = onTable
			return l.openView(c)
		})
		elems = append(elems, l.viewButton)
	}
	if len(elems) == 0 {
		return
	}
	l.bar = form.New[map[string]any](form.Row(elems...).Right().Wrapping()).
		OnChange(func(*kit.Ctx) tea.Cmd { l.refilter(); return nil }).
		OnEdge(func(c *kit.Ctx, a form.Action) tea.Cmd {
			if a == form.Next {
				l.next(onBar)
			} else {
				l.focus = onTable
			}
			return nil
		})
}

// opButton is an action row button, off while its action has no records.
type opButton struct {
	*form.Button
	enabled func() bool
}

// [opButton] implements [form.Element]
var _ form.Element = (*opButton)(nil)

// [opButton] implements [form.Part]
var _ form.Part = (*opButton)(nil)

// [opButton] implements [kit.Disabler]
var _ kit.Disabler = (*opButton)(nil)

func (b *opButton) Elements() []form.Element { return []form.Element{b} }
func (b *opButton) IsDisabled() bool         { return b.Button.IsDisabled() || !b.enabled() }
func (b *opButton) Focusable() bool          { return !b.IsDisabled() }

// buildRow puts the labelled operations as buttons below the table.
func (l *List[R, ID]) buildRow() {
	l.row, l.buttons = nil, nil
	var elems []form.Element
	for _, a := range l.ops {
		if a.label == nil || a.menu {
			continue
		}
		run := l.run(a)
		// an action done by button leaves focus on the table it acts on
		press := func(c *kit.Ctx) tea.Cmd { l.focus = onTable; return run(c) }
		b := &opButton{form.NewButton(a.label, press), func() bool { return l.enabled(a) }}
		l.buttons = append(l.buttons, b)
		elems = append(elems, b)
	}
	if len(elems) == 0 {
		return
	}
	l.row = form.New[map[string]any](form.Row(elems...).Right().Wrapping()).
		OnEdge(func(c *kit.Ctx, a form.Action) tea.Cmd {
			if a == form.Next {
				l.focus = onTable
			} else {
				l.prev(onRow)
			}
			return nil
		})
}

func (l *List[R, ID]) toTable(*kit.Ctx) tea.Cmd { l.focus = onTable; return nil }

// reachable reports whether a can take focus now.
func (l *List[R, ID]) reachable(a area) bool {
	switch a {
	case onBar:
		return l.barShown
	case onRow:
		if !l.rowShown {
			return false
		}
		for _, b := range l.buttons {
			if b.Focusable() {
				return true
			}
		}
		return false
	}
	return true
}

// next moves focus from a on to the next area: table, bar, row.
func (l *List[R, ID]) next(from area) {
	for a := from + 1; a <= onRow; a++ {
		if l.reachable(a) {
			l.enter(a, true)
			return
		}
	}
	l.focus = onTable
}

// prev moves focus from a back to the previous area, wrapping to the row.
func (l *List[R, ID]) prev(from area) {
	if from == onTable {
		from = onRow + 1
	}
	for a := from - 1; a > onTable; a-- {
		if l.reachable(a) {
			l.enter(a, false)
			return
		}
	}
	l.focus = onTable
}

// enter focuses area a at its first or last element.
func (l *List[R, ID]) enter(a area, first bool) {
	l.focus = a
	f := l.bar
	if a == onRow {
		f = l.row
	}
	if f == nil {
		return
	}
	if first {
		f.FocusFirst()
	} else {
		f.FocusLast()
	}
}

// joinedWidth is the width of elements side by side, one column apart.
func joinedWidth(widths ...int) int {
	total := 0
	for _, w := range widths {
		total += w
	}
	return total + max(0, len(widths)-1)
}

// barFits reports whether each bar element fits width w; the bar wraps.
func (l *List[R, ID]) barFits(w int) bool {
	widest := 0
	if l.search != nil {
		widest = max(widest, l.search.NaturalWidth())
	}
	if l.filters != nil {
		// chips wrap, so the filter button is what has to fit
		widest = max(widest, l.filters.MinWidth())
	}
	if l.viewButton != nil {
		widest = max(widest, l.viewButton.NaturalWidth())
	}
	return widest <= w
}

// rowWidth is the width the action row needs.
func (l *List[R, ID]) rowWidth() int {
	ws := make([]int, len(l.buttons))
	for i, b := range l.buttons {
		ws[i] = b.NaturalWidth()
	}
	return joinedWidth(ws...)
}

// wrapWidth is the narrowest list whose action row may wrap.
const wrapWidth = 50

// rowLines is how many lines the action row takes in width w above free
// lines, 0 when it does not fit: one, or two if enough is left for the table.
func (l *List[R, ID]) rowLines(c *kit.Ctx, w, free int) int {
	switch {
	case l.row == nil || free <= 4:
	case l.rowWidth() <= w:
		return 1
	case w >= wrapWidth && free >= 12 && lipgloss.Height(c.Render(l.row, w, 3)) == 2:
		return 2
	}
	return 0
}

// counter is the number of checked records, shown beside the action row.
func (l *List[R, ID]) counter() string {
	if n := l.table.CheckedCount(); n > 0 && l.toggleOn == nil {
		return i18n.T("crud.selected_count", n)
	}
	return ""
}
