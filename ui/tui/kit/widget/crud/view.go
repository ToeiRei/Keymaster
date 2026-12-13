// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// Grouping is a way to group the records the user can pick in the view
// options; build one with [GroupBy].
type Grouping[R any] struct {
	label  fmt.Stringer
	levels []widget.Group[R]
}

// GroupBy groups by the levels, outermost first (see [widget.Group]).
func GroupBy[R any](label fmt.Stringer, levels ...widget.Group[R]) Grouping[R] {
	return Grouping[R]{label, levels}
}

// view is what the user set in the view options; the sort lives in the
// table, which offers it itself.
type view struct {
	// group is the index of the grouping, -1 for none
	group  int
	hidden map[int]bool
	// shown are the indices of the shown columns
	shown []int
}

// viewData is the form data of the view options.
type viewData struct {
	Group   int   `form:"group"`
	Columns []int `form:"columns"`
}

func (l *List[R, ID]) hasView() bool { return len(l.groupings) > 0 || len(l.hideable) > 0 }

// applyView shows the columns that are not hidden and keeps the sort.
func (l *List[R, ID]) applyView() {
	sorted, dir := l.sortedColumn()
	l.view.shown = l.view.shown[:0]
	var cols []widget.Column[R]
	for i, col := range l.columns {
		if !l.view.hidden[i] {
			l.view.shown = append(l.view.shown, i)
			cols = append(cols, col)
		}
	}
	l.table.Columns = cols
	l.sortBy(sorted, dir)
}

// sortedColumn returns the index of the sorted column in l.columns, or -1.
func (l *List[R, ID]) sortedColumn() (int, widget.SortDir) {
	col, dir := l.table.Sorted()
	if col < 0 || col >= len(l.view.shown) {
		return -1, widget.SortNone
	}
	return l.view.shown[col], dir
}

// sortBy sorts by column col of l.columns; a hidden column unsorts.
func (l *List[R, ID]) sortBy(col int, dir widget.SortDir) {
	l.table.SortBy(slices.Index(l.view.shown, col), dir)
}

func (l *List[R, ID]) setView(d viewData) {
	l.view.group = d.Group
	var levels []widget.Group[R]
	if d.Group >= 0 && d.Group < len(l.groupings) {
		levels = l.groupings[d.Group].levels
	}
	l.table.Groups(levels...)
	l.view.hidden = map[int]bool{}
	for _, i := range l.hideable {
		if !slices.Contains(d.Columns, i) {
			l.view.hidden[i] = true
		}
	}
	l.applyView()
}

func (l *List[R, ID]) viewData() viewData {
	var shown []int
	for _, i := range l.hideable {
		if !l.view.hidden[i] {
			shown = append(shown, i)
		}
	}
	return viewData{l.view.group, shown}
}

func (l *List[R, ID]) columnTitle(i int) string { return l.columns[i].Title.String() }

// openView opens the view options: grouping and shown columns, as far as
// there is something to choose.
func (l *List[R, ID]) openView(c *kit.Ctx) tea.Cmd {
	var rows []form.Part
	if len(l.groupings) > 0 {
		rows = append(rows, form.NewChoice("group", i18n.Text("crud.group_by"),
			append([]int{-1}, indices(len(l.groupings))...), func(i int) string {
				if i < 0 {
					return i18n.T("crud.group_none")
				}
				return l.groupings[i].label.String()
			}))
	}
	if len(l.hideable) > 0 {
		rows = append(rows, form.NewCheckGroup("columns", i18n.Text("crud.columns"), l.hideable, l.columnTitle))
	}
	f := popupForm(i18n.Text("crud.view_title"), rows, i18n.Text("crud.btn_apply"), func(c *kit.Ctx, d viewData) tea.Cmd {
		c.Close()
		l.setView(d)
		return nil
	})
	c.Open(f.SetInitial(l.viewData()))
	return nil
}
