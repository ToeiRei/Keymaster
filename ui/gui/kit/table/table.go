// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package table is a typed list of records on go-gui's data grid: sort by
// clicking a header, a quick filter and column filters, single or multi
// selection, activation with Enter or a double click.
//
//	t := table.New("keys", func(k Key) string { return k.ID },
//		table.Column[Key]{ID: "comment", Title: "Comment", Text: Key.Comment}).
//		Multi().OnActivate(edit)
//	t.SetItems(keys)
//	... t.View(w) in the page's view ...
package table

import (
	"cmp"
	"slices"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/datagrid"
)

// defaultWidth is the grid's width for a column without one.
const defaultWidth = 120

// Column is a column of a [Table].
type Column[R any] struct {
	ID, Title string
	Text      func(R) string
	// Compare orders by something other than the text, such as a time;
	// nil sorts by the text.
	Compare func(a, b R) int
	// Width is the starting width; 0 takes the grid's default.
	Width float32
	// Fill makes this column take the room the others leave; without one
	// the last column does.
	Fill bool
}

// Table shows records of type R. It keeps the items, the query and the
// selection between frames; only the frame thread may use it.
type Table[R any] struct {
	id         string
	key        func(R) string
	cols       []Column[R]
	multi      bool
	filter     string
	maxHeight  float32
	onActivate func(*gg.Window, R)
	onSelect   func(*gg.Window, []R)

	all   []R
	query datagrid.GridQueryState
	sel   datagrid.GridSelection
	// rows caches what the grid shows for all and query
	rows    []datagrid.GridRow
	visible []R
	stale   bool
	// width is the grid's width in the last frame, 0 before the first
	width float32
}

// New is a table with the grid ID id; key identifies a record and must be
// unique among the items.
func New[R any](id string, key func(R) string, cols ...Column[R]) *Table[R] {
	return &Table[R]{id: id, key: key, cols: cols, stale: true}
}

// Multi allows selecting several records.
func (t *Table[R]) Multi() *Table[R] { t.multi = true; return t }

// QuickFilter shows the quick filter field with the placeholder text.
func (t *Table[R]) QuickFilter(placeholder string) *Table[R] { t.filter = placeholder; return t }

// MaxHeight caps the height; the rows scroll beyond it.
func (t *Table[R]) MaxHeight(h float32) *Table[R] { t.maxHeight = h; return t }

// OnActivate runs fn for a record activated with Enter or a double click.
func (t *Table[R]) OnActivate(fn func(*gg.Window, R)) *Table[R] { t.onActivate = fn; return t }

// OnSelect runs fn with the selected records whenever the selection changes.
func (t *Table[R]) OnSelect(fn func(*gg.Window, []R)) *Table[R] { t.onSelect = fn; return t }

// SetItems replaces the records; the selection keeps those still there.
func (t *Table[R]) SetItems(items []R) {
	t.all = items
	keep := make(map[string]bool, len(t.sel.SelectedRowIDs))
	for _, r := range items {
		if k := t.key(r); t.sel.SelectedRowIDs[k] {
			keep[k] = true
		}
	}
	t.sel.SelectedRowIDs = keep
	if !keep[t.sel.ActiveRowID] {
		t.sel.ActiveRowID = ""
	}
	if !keep[t.sel.AnchorRowID] {
		t.sel.AnchorRowID = ""
	}
	t.stale = true
}

// Items are all records, whether the filters show them or not.
func (t *Table[R]) Items() []R { return t.all }

// Visible are the records the filters let through, in the shown order.
func (t *Table[R]) Visible() []R {
	t.refresh()
	return t.visible
}

// Selected are the selected records that are visible, in the shown order.
func (t *Table[R]) Selected() []R {
	var out []R
	for _, r := range t.Visible() {
		if t.sel.SelectedRowIDs[t.key(r)] {
			out = append(out, r)
		}
	}
	return out
}

// Select selects the records with the keys, and only those.
func (t *Table[R]) Select(keys ...string) {
	t.sel.SelectedRowIDs = make(map[string]bool, len(keys))
	for _, k := range keys {
		t.sel.SelectedRowIDs[k] = true
	}
	t.sel.ActiveRowID, t.sel.AnchorRowID = "", ""
	if len(keys) > 0 {
		t.sel.ActiveRowID, t.sel.AnchorRowID = keys[0], keys[0]
	}
}

// View is the grid.
func (t *Table[R]) View(w *gg.Window) gg.View {
	t.refresh()
	cols := make([]datagrid.GridColumnCfg, len(t.cols))
	for i, c := range t.cols {
		cols[i] = datagrid.GridColumnCfg{ID: c.ID, Title: c.Title, Sortable: true, Filterable: true, Resizable: true}
		if c.Width > 0 {
			cols[i].Width = gg.SomeF(c.Width)
		}
	}
	t.stretch(cols)
	off := false
	grid := datagrid.New(w, datagrid.DataGridCfg{
		ID:                     t.id,
		Columns:                cols,
		Rows:                   t.rows,
		Query:                  t.query,
		Selection:              t.sel,
		MultiSelect:            &t.multi,
		RangeSelect:            &t.multi,
		AllowCreate:            &off,
		AllowDelete:            &off,
		ShowQuickFilter:        t.filter != "",
		QuickFilterPlaceholder: t.filter,
		Sizing:                 gg.FillFill,
		MaxHeight:              t.maxHeight,
		OnQueryChange: func(q datagrid.GridQueryState, _ gg.EventCtx) {
			t.query, t.stale = q.Clone(), true
		},
		OnSelectionChange: func(s datagrid.GridSelection, ctx gg.EventCtx) {
			t.sel = s
			if t.onSelect != nil {
				t.onSelect(ctx.Window, t.Selected())
			}
		},
		OnRowActivate: func(row datagrid.GridRow, ctx gg.EventCtx) {
			if t.onActivate == nil {
				return
			}
			for _, r := range t.visible {
				if t.key(r) == row.ID {
					t.onActivate(ctx.Window, r)
					return
				}
			}
		},
	})
	// the grid has no stretching column: the frame it fills tells the
	// width for the next frame
	return gg.Column(gg.ContainerCfg{
		Sizing:    gg.FillFill,
		MaxHeight: t.maxHeight,
		Padding:   gg.NoPadding,
		Content:   []gg.View{grid},
		AmendLayout: func(ctx gg.EventCtx) {
			if w := ctx.Layout.Shape.Width; w > 0 && (w-t.width > 1 || t.width-w > 1) {
				t.width = w
				ctx.Window.InvalidateLayout()
			}
		},
	})
}

// slack is the room the grid needs beside its columns: borders and the
// vertical scrollbar.
const slack = 18

// stretch widens the fill column so the columns fill the grid; it pins
// that column's width, so only the others resize by hand.
func (t *Table[R]) stretch(cols []datagrid.GridColumnCfg) {
	if t.width <= 0 || len(cols) == 0 {
		return
	}
	fill := len(cols) - 1
	for i, c := range t.cols {
		if c.Fill {
			fill = i
		}
	}
	used := float32(0)
	for i, c := range cols {
		if i != fill {
			used += c.Width.Get(defaultWidth)
		}
	}
	c := &cols[fill]
	w := gg.SomeF(max(t.width-used-slack, c.Width.Get(defaultWidth)))
	c.Width, c.MinWidth, c.MaxWidth = w, w, w
}

// refresh applies the query to the items when either changed.
func (t *Table[R]) refresh() {
	if !t.stale {
		return
	}
	t.stale = false
	type entry struct {
		r   R
		row datagrid.GridRow
	}
	var shown []entry
	for _, r := range t.all {
		row := datagrid.GridRow{ID: t.key(r), Cells: make(map[string]string, len(t.cols))}
		for _, c := range t.cols {
			row.Cells[c.ID] = c.Text(r)
		}
		if matches(row, t.query) {
			shown = append(shown, entry{r, row})
		}
	}
	// the last sort is the weakest, so it goes first; stable keeps it
	for _, s := range slices.Backward(t.query.Sorts) {
		c := t.column(s.ColID)
		if c == nil {
			continue
		}
		compare := c.Compare
		if compare == nil {
			compare = func(a, b R) int { return cmp.Compare(strings.ToLower(c.Text(a)), strings.ToLower(c.Text(b))) }
		}
		slices.SortStableFunc(shown, func(a, b entry) int {
			if s.Dir == datagrid.GridSortDesc {
				return compare(b.r, a.r)
			}
			return compare(a.r, b.r)
		})
	}
	t.visible, t.rows = make([]R, len(shown)), make([]datagrid.GridRow, len(shown))
	for i, e := range shown {
		t.visible[i], t.rows[i] = e.r, e.row
	}
}

func (t *Table[R]) column(id string) *Column[R] {
	for i := range t.cols {
		if t.cols[i].ID == id {
			return &t.cols[i]
		}
	}
	return nil
}

// matches reports whether row passes the quick filter (any cell) and every
// column filter, ignoring case.
func matches(row datagrid.GridRow, q datagrid.GridQueryState) bool {
	if q.QuickFilter != "" {
		needle := strings.ToLower(q.QuickFilter)
		found := false
		for _, v := range row.Cells {
			if strings.Contains(strings.ToLower(v), needle) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	for _, f := range q.Filters {
		v, want := strings.ToLower(row.Cells[f.ColID]), strings.ToLower(f.Value)
		var ok bool
		switch f.Op {
		case "equals":
			ok = v == want
		case "starts_with":
			ok = strings.HasPrefix(v, want)
		case "ends_with":
			ok = strings.HasSuffix(v, want)
		default:
			ok = strings.Contains(v, want)
		}
		if !ok {
			return false
		}
	}
	return true
}
