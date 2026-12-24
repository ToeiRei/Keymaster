// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package table is a typed list of records on go-gui's data grid: sort by
// clicking a header, a quick filter and column filters, single or multi
// selection, activation with Enter or a double click, optional grouping.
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
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/datagrid"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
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
	// Look, if set, makes a record's cell stand out.
	Look func(R) Look
}

// Look is how a cell stands out: its text in Color, see [kit.Hue], or in
// the theme's color of Tone.
type Look struct {
	Color string
	Tone  kit.Tone
}

// GroupKey is a group on one level: Text names it; Last sorts it after the
// others, e.g. "untagged"; Color colors the text of its cells.
type GroupKey struct {
	Text  string
	Last  bool
	Color string
}

// Grouping groups the records under headers. Levels title the levels,
// outermost first; Paths places a record into one group per level, at least
// once. A record with several paths shows in each of their groups.
type Grouping[R any] struct {
	Label  string
	Levels []string
	Paths  func(R) [][]GroupKey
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
	grouping   *Grouping[R]

	all   []R
	query datagrid.GridQueryState
	// selected are the keys of the selected records; the grid selects
	// rows, and grouped, a record has a row in each of its groups
	selected map[string]bool
	// sel keeps the grid's active and anchor row
	sel datagrid.GridSelection
	// rows caches what the grid shows for all and query; keyOf is the
	// record key of each row
	rows  []datagrid.GridRow
	keyOf map[string]string
	// looks are the cells that stand out, by row and column
	looks   map[string]map[string]Look
	visible []R
	stale   bool
	// width is the grid's width in the last frame, 0 before the first
	width float32
	// hidden are the columns the user hid with the column chooser
	hidden  map[string]bool
	chooser bool
	// chips, if set, are shown on a line under each record's row, unless
	// chipsOff; collapsed are the records whose line the user closed
	chips     func(R) []Chip
	chipsOf   map[string][]Chip
	chipsOff  bool
	collapsed map[string]bool
}

// Chip is a marker under a row: Text on Color, see [kit.Hue].
type Chip struct {
	Text, Color string
}

// chipsCell is a cell without a column, for the quick filter to find chips.
const chipsCell = "kit_chips"

// Chips shows the chips fn gives on a line under each record's row, e.g.
// its tags; the arrow in the row closes and opens the line. The quick
// filter finds them too.
func (t *Table[R]) Chips(fn func(R) []Chip) *Table[R] {
	t.chips, t.collapsed, t.stale = fn, map[string]bool{}, true
	return t
}

// ShowChips shows or hides all chip lines.
func (t *Table[R]) ShowChips(on bool) { t.chipsOff = !on }

// ChipsShown tells whether the chip lines are shown.
func (t *Table[R]) ChipsShown() bool { return t.chips != nil && !t.chipsOff }

// toggleWidth is the room the grid's arrow takes in the first column.
const toggleWidth = 16

// chipLine is the line of chips under a row.
func (t *Table[R]) chipLine(row datagrid.GridRow, _ *gg.Window) gg.View {
	chips := t.chipsOf[row.ID]
	views := make([]gg.View, len(chips))
	for i, c := range chips {
		views[i] = kit.Ring(c.Text, c.Color)
	}
	return gg.Row(gg.ContainerCfg{Padding: gg.NoPadding, Spacing: gg.SpacingSmall, VAlign: gg.VAlignMiddle, Content: views})
}

// detailView draws the chip lines, nil while they are not shown.
func (t *Table[R]) detailView() func(datagrid.GridRow, *gg.Window) gg.View {
	if !t.ChipsShown() {
		return nil
	}
	return t.chipLine
}

// expanded are the rows with an open chip line.
func (t *Table[R]) expanded() map[string]bool {
	ids := make(map[string]bool, len(t.chipsOf))
	for id := range t.chipsOf {
		if !t.collapsed[t.keyOf[id]] {
			ids[id] = true
		}
	}
	return ids
}

// toggleChips takes the lines the user opened and closed with the arrows.
func (t *Table[R]) toggleChips(next map[string]bool, _ gg.EventCtx) {
	for id := range t.chipsOf {
		if k := t.keyOf[id]; next[id] {
			delete(t.collapsed, k)
		} else {
			t.collapsed[k] = true
		}
	}
}

// onToggleChips is the arrows' handler, nil while the lines are not shown.
func (t *Table[R]) onToggleChips() func(map[string]bool, gg.EventCtx) {
	if !t.ChipsShown() {
		return nil
	}
	return t.toggleChips
}

// New is a table with the grid ID id; key identifies a record and must be
// unique among the items.
func New[R any](id string, key func(R) string, cols ...Column[R]) *Table[R] {
	return &Table[R]{id: id, key: key, cols: cols, selected: map[string]bool{}, stale: true}
}

// Multi allows selecting several records.
func (t *Table[R]) Multi() *Table[R] { t.multi = true; return t }

// QuickFilter shows the quick filter field with the placeholder text.
func (t *Table[R]) QuickFilter(placeholder string) *Table[R] { t.filter = placeholder; return t }

// ColumnChooser lets the user hide columns, for tables with many.
func (t *Table[R]) ColumnChooser() *Table[R] { t.chooser = true; return t }

// MaxHeight caps the height; the rows scroll beyond it.
func (t *Table[R]) MaxHeight(h float32) *Table[R] { t.maxHeight = h; return t }

// OnActivate runs fn for a record activated with Enter or a double click.
func (t *Table[R]) OnActivate(fn func(*gg.Window, R)) *Table[R] { t.onActivate = fn; return t }

// OnSelect runs fn with the selected records whenever the selection changes.
func (t *Table[R]) OnSelect(fn func(*gg.Window, []R)) *Table[R] { t.onSelect = fn; return t }

// GroupBy groups the records by g; nil shows them ungrouped.
func (t *Table[R]) GroupBy(g *Grouping[R]) {
	t.grouping = g
	t.query.Filters = slices.DeleteFunc(slices.Clone(t.query.Filters), func(f datagrid.GridFilter) bool {
		return strings.HasPrefix(f.ColID, groupPrefix)
	})
	t.stale = true
}

// SetItems replaces the records; the selection keeps those still there.
func (t *Table[R]) SetItems(items []R) {
	t.all = items
	keep := make(map[string]bool, len(t.selected))
	for _, r := range items {
		if k := t.key(r); t.selected[k] {
			keep[k] = true
		}
	}
	t.selected = keep
	t.stale = true
}

// Items are all records, whether the filters show them or not.
func (t *Table[R]) Items() []R { return t.all }

// Visible are the records the filters let through, in the shown order, each
// once.
func (t *Table[R]) Visible() []R {
	t.refresh()
	return t.visible
}

// Selected are the selected records that are visible, in the shown order.
func (t *Table[R]) Selected() []R {
	var out []R
	for _, r := range t.Visible() {
		if t.selected[t.key(r)] {
			out = append(out, r)
		}
	}
	return out
}

// Select selects the records with the keys, and only those.
func (t *Table[R]) Select(keys ...string) {
	t.selected = make(map[string]bool, len(keys))
	for _, k := range keys {
		t.selected[k] = true
	}
	t.sel.ActiveRowID, t.sel.AnchorRowID = "", ""
	if len(keys) > 0 {
		t.refresh()
		for _, row := range t.rows {
			if t.keyOf[row.ID] == keys[0] {
				t.sel.ActiveRowID, t.sel.AnchorRowID = row.ID, row.ID
				break
			}
		}
	}
}

// selection is the grid's selection: every row of a selected record.
func (t *Table[R]) selection() datagrid.GridSelection {
	s := datagrid.GridSelection{SelectedRowIDs: map[string]bool{}}
	for _, row := range t.rows {
		if t.selected[t.keyOf[row.ID]] {
			s.SelectedRowIDs[row.ID] = true
		}
	}
	if _, ok := t.keyOf[t.sel.ActiveRowID]; ok {
		s.ActiveRowID = t.sel.ActiveRowID
	}
	if _, ok := t.keyOf[t.sel.AnchorRowID]; ok {
		s.AnchorRowID = t.sel.AnchorRowID
	}
	return s
}

// changeSelection takes the rows the grid selected and unselected since
// prev as records.
func (t *Table[R]) changeSelection(prev, next datagrid.GridSelection) {
	for id := range prev.SelectedRowIDs {
		if !next.SelectedRowIDs[id] {
			delete(t.selected, t.keyOf[id])
		}
	}
	for id := range next.SelectedRowIDs {
		if !prev.SelectedRowIDs[id] {
			t.selected[t.keyOf[id]] = true
		}
	}
	t.sel = next
}

// groupWidth is the starting width of a group column.
const groupWidth = 80

// groupPrefix starts the IDs of the group columns.
const groupPrefix = "kit_group_"

func groupCol(level int) string { return groupPrefix + strconv.Itoa(level) }

// View is the grid.
func (t *Table[R]) View(w *gg.Window) gg.View {
	t.refresh()
	var cols []datagrid.GridColumnCfg
	var groupBy []string
	if g := t.grouping; g != nil {
		for i, title := range g.Levels {
			// narrow: the group headers say the same
			cols = append(cols, datagrid.GridColumnCfg{ID: groupCol(i), Title: title, Width: gg.SomeF(groupWidth), Filterable: true})
			groupBy = append(groupBy, groupCol(i))
		}
	}
	for _, c := range t.cols {
		col := datagrid.GridColumnCfg{ID: c.ID, Title: c.Title, Sortable: true, Filterable: true}
		if c.Width > 0 {
			col.Width = gg.SomeF(c.Width)
		}
		cols = append(cols, col)
	}
	if t.ChipsShown() {
		// the arrows sit in the first visible column; pinned, it keeps the
		// chip lines from reaching past the columns
		for i := range cols {
			if !t.hidden[cols[i].ID] {
				cols[i].Width = gg.SomeF(cols[i].Width.Get(defaultWidth) + toggleWidth)
				cols[i].Pin = datagrid.GridColumnPinLeft
				break
			}
		}
	}
	t.fit(cols, len(groupBy))
	off := false
	sel := t.selection()
	grid := datagrid.New(w, datagrid.DataGridCfg{
		ID:                     t.id,
		Columns:                cols,
		Rows:                   t.rows,
		GroupBy:                groupBy,
		Query:                  t.query,
		Selection:              sel,
		MultiSelect:            &t.multi,
		RangeSelect:            &t.multi,
		AllowCreate:            &off,
		AllowDelete:            &off,
		ShowColumnChooser:      t.chooser,
		CellFormat:             t.cellFormat,
		DetailRowView:          t.detailView(),
		DetailExpandedRowIDs:   t.expanded(),
		OnDetailExpandedChange: t.onToggleChips(),
		HiddenColumnIDs:        t.hidden,
		OnHiddenColumnsChange:  func(h map[string]bool, _ gg.EventCtx) { t.hidden = h },
		ShowQuickFilter:        t.filter != "",
		QuickFilterPlaceholder: t.filter,
		Sizing:                 gg.FillFill,
		MaxHeight:              t.maxHeight,
		OnQueryChange: func(q datagrid.GridQueryState, _ gg.EventCtx) {
			t.query, t.stale = q.Clone(), true
		},
		OnSelectionChange: func(s datagrid.GridSelection, ctx gg.EventCtx) {
			t.changeSelection(sel, s)
			if t.onSelect != nil {
				t.onSelect(ctx.Window, t.Selected())
			}
		},
		OnRowActivate: func(row datagrid.GridRow, ctx gg.EventCtx) {
			if t.onActivate == nil {
				return
			}
			for _, r := range t.visible {
				if t.key(r) == t.keyOf[row.ID] {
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

// cellFormat colors the cells that stand out.
func (t *Table[R]) cellFormat(row datagrid.GridRow, _ int, col datagrid.GridColumnCfg, _ string, _ *gg.Window) datagrid.GridCellFormat {
	l, ok := t.looks[row.ID][col.ID]
	if !ok {
		return datagrid.GridCellFormat{}
	}
	if c, ok := kit.Hue(l.Color); ok {
		return datagrid.GridCellFormat{HasTextColor: true, TextColor: c}
	}
	if c, ok := l.Tone.Color(); ok {
		return datagrid.GridCellFormat{HasTextColor: true, TextColor: c}
	}
	return datagrid.GridCellFormat{}
}

// slack is the room the grid needs beside its columns: borders and the
// vertical scrollbar.
const slack = 18

// minWidth is the narrowest a column gets to fit the grid.
const minWidth = 56

// fit sizes the visible columns to fill the grid exactly: the fill column
// takes the room left over; when there is too little, it gives up its room
// first, then the others shrink in proportion. The grid keeps widths it has seen, so fit pins
// each one. The first skip columns are not the table's own.
func (t *Table[R]) fit(cols []datagrid.GridColumnCfg, skip int) {
	if t.width <= 0 || len(cols) == 0 {
		return
	}
	// the fill column is the visible one marked Fill, else the last visible
	fill, marked := -1, false
	total := float32(0)
	for i, c := range cols {
		if t.hidden[c.ID] {
			continue
		}
		total += c.Width.Get(defaultWidth)
		own := i >= skip && t.cols[i-skip].Fill
		if own || !marked {
			fill, marked = i, own
		}
	}
	if fill < 0 {
		return
	}
	floor := func(natural float32) float32 { return min(minWidth, natural) }
	avail := t.width - slack
	fillNat := cols[fill].Width.Get(defaultWidth)
	others := total - fillNat
	fillW := max(floor(fillNat), avail-others)
	scale := float32(1)
	if others > 0 {
		scale = min(1, (avail-fillW)/others)
	}
	for i := range cols {
		c := &cols[i]
		natural := c.Width.Get(defaultWidth)
		w := max(floor(natural), natural*scale)
		if i == fill {
			w = fillW
		}
		c.Width, c.MinWidth, c.MaxWidth = gg.SomeF(w), gg.SomeF(w), gg.SomeF(w)
	}
}

// rowSep joins a record's key and group path into a row ID.
const rowSep = "\x1f"

// refresh applies the grouping and the query to the items when one of them
// changed.
func (t *Table[R]) refresh() {
	if !t.stale {
		return
	}
	t.stale = false
	type entry struct {
		r     R
		key   string
		path  []GroupKey
		row   datagrid.GridRow
		looks map[string]Look
		chips []Chip
	}
	var shown []entry
	for _, r := range t.all {
		key := t.key(r)
		var chips []Chip
		if t.chips != nil {
			chips = t.chips(r)
		}
		paths := [][]GroupKey{nil}
		if t.grouping != nil {
			paths = t.grouping.Paths(r)
		}
		for _, path := range paths {
			row := datagrid.GridRow{ID: key, Cells: make(map[string]string, len(t.cols)+len(path))}
			looks := map[string]Look{}
			for i, gk := range path {
				row.ID += rowSep + gk.Text
				row.Cells[groupCol(i)] = gk.Text
				if gk.Color != "" {
					looks[groupCol(i)] = Look{Color: gk.Color}
				}
			}
			for _, c := range t.cols {
				row.Cells[c.ID] = c.Text(r)
				if c.Look != nil {
					if l := c.Look(r); l != (Look{}) {
						looks[c.ID] = l
					}
				}
			}
			if len(chips) > 0 {
				texts := make([]string, len(chips))
				for i, c := range chips {
					texts[i] = c.Text
				}
				row.Cells[chipsCell] = strings.Join(texts, "\n")
			}
			if matches(row, t.query) {
				shown = append(shown, entry{r, key, path, row, looks, chips})
			}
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
	// the groups come first, and the grid needs each group's rows together
	slices.SortStableFunc(shown, func(a, b entry) int { return comparePaths(a.path, b.path) })
	t.visible, t.rows = nil, make([]datagrid.GridRow, len(shown))
	t.keyOf = make(map[string]string, len(shown))
	t.looks = make(map[string]map[string]Look)
	t.chipsOf = make(map[string][]Chip)
	seen := make(map[string]bool, len(shown))
	for i, e := range shown {
		t.rows[i], t.keyOf[e.row.ID] = e.row, e.key
		if len(e.looks) > 0 {
			t.looks[e.row.ID] = e.looks
		}
		if len(e.chips) > 0 {
			t.chipsOf[e.row.ID] = e.chips
		}
		if !seen[e.key] {
			seen[e.key] = true
			t.visible = append(t.visible, e.r)
		}
	}
}

// comparePaths orders groups by their keys, level by level.
func comparePaths(a, b []GroupKey) int {
	for i := range min(len(a), len(b)) {
		if a[i].Last != b[i].Last {
			if a[i].Last {
				return 1
			}
			return -1
		}
		if c := cmp.Compare(strings.ToLower(a[i].Text), strings.ToLower(b[i].Text)); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

func (t *Table[R]) column(id string) *Column[R] {
	for i := range t.cols {
		if t.cols[i].ID == id {
			return &t.cols[i]
		}
	}
	return nil
}

// matches reports whether row passes the quick filter (any cell or chip) and every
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
