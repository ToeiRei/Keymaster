// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

type Column[T any] struct {
	Title fmt.Stringer
	// Size is the width, resolved like a stack item; Fit measures the title
	// and all values. The zero Size, which is also Fixed(0), means
	// [AutoWidth]; Fixed(0).Shrink() hides the column.
	Size  layout.Size
	Value func(T) string
	// Compare makes the column sortable; nil leaves it unsortable.
	Compare func(a, b T) int
	// Cell, when set, draws the value styled, e.g. as colored chips; search
	// and sorting still use Value.
	Cell func(st *theme.Styles, t T) string
}

// AutoWidth fits the content, grows into free space and shrinks on overflow;
// it is the default of [Column.Size].
func AutoWidth() layout.Size { return layout.Fit().Grow(1).Shrink() }

// TextColumn is a column of text, sorted ignoring case.
func TextColumn[T any](title fmt.Stringer, size layout.Size, value func(T) string) Column[T] {
	return Column[T]{title, size, value, CompareText(value), nil}
}

// CountColumn is a column of numbers, sorted by value; it fits them and
// keeps that width unless it exceeds a fair share.
func CountColumn[T any](title fmt.Stringer, n func(T) int) Column[T] {
	return Column[T]{title, layout.Fit().Shrink(), func(t T) string { return strconv.Itoa(n(t)) }, CompareBy(n), nil}
}

// CompareBy compares items by a key, for [Column.Compare].
func CompareBy[T any, K cmp.Ordered](key func(T) K) func(a, b T) int {
	return func(a, b T) int { return cmp.Compare(key(a), key(b)) }
}

// CompareText compares items by a text ignoring case, for [Column.Compare].
func CompareText[T any](text func(T) string) func(a, b T) int {
	return func(a, b T) int { return strings.Compare(strings.ToLower(text(a)), strings.ToLower(text(b))) }
}

// CompareBool compares items by a flag, false first, for [Column.Compare].
func CompareBool[T any](flag func(T) bool) func(a, b T) int {
	return func(a, b T) int {
		switch x, y := flag(a), flag(b); {
		case x == y:
			return 0
		case y:
			return -1
		}
		return 1
	}
}

// SortDir is the direction of the sorted column.
type SortDir int

const (
	SortNone SortDir = iota
	SortAsc
	SortDesc
)

// Table is a [List] with columns under a header line. Group rows span the
// width instead of a tree.
type Table[T any] struct {
	rows[Table[T], T]
	// Columns are changed by assigning a new slice; a column changed in
	// place keeps its measured width until SetItems or Measure.
	Columns []Column[T]
	sortCol int
	sortDir SortDir
	// ws are the column widths of the last render, for header clicks
	ws []int
	// measured are the items of the last SetItems, which Fit columns are
	// measured over; fits caches their widths (-1: not yet) for the Columns
	// starting at fitFor
	measured []T
	fits     []int
	fitFor   *Column[T]
}

// [Table] implements [kit.Component]
var _ kit.Component = (*Table[any])(nil)

// [Table] implements [kit.Keyed]
var _ kit.Keyed = (*Table[any])(nil)

// [Table] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Table[any])(nil)

// [Table] implements [kit.Disabler]
var _ kit.Disabler = (*Table[any])(nil)

// SetItems replaces the items, see [List.SetItems], and measures the
// columns anew; [Table.Show] shows a subset without measuring.
func (t *Table[T]) SetItems(items []T) {
	t.Measure(items)
	t.rows.SetItems(items)
}

// Measure sizes the Fit columns over items from now on, e.g. all records
// while [Table.Show] shows the ones a search finds.
func (t *Table[T]) Measure(items []T) { t.measured, t.fits = items, nil }

func NewTable[T any](columns ...Column[T]) *Table[T] {
	t := &Table[T]{Columns: columns, sortCol: -1}
	t.self, t.flatGroups = t, true
	t.SetItems(nil)
	return t
}

func (t *Table[T]) Bindings(c *kit.Ctx) []kit.Binding {
	bs := t.bindings(c)
	if slices.ContainsFunc(t.Columns, func(col Column[T]) bool { return col.Compare != nil }) {
		bs = append(bs,
			kit.Binding{Key: keys.SortAsc(), Do: act(func() { t.step(SortAsc) }), Minor: true},
			kit.Binding{Key: keys.SortDesc(), Do: act(func() { t.step(SortDesc) }), Minor: true},
		)
	}
	return bs
}

// SortBy sorts the items by column col within their groups. SortNone, or a
// column without Compare, shows them in their order.
func (t *Table[T]) SortBy(col int, dir SortDir) *Table[T] {
	if col < 0 || col >= len(t.Columns) || t.Columns[col].Compare == nil || dir == SortNone {
		col, dir = -1, SortNone
	}
	t.sortCol, t.sortDir = col, dir
	t.sorter = nil
	if col >= 0 {
		compare := t.Columns[col].Compare
		t.sorter = compare
		if dir == SortDesc {
			t.sorter = func(a, b T) int { return compare(b, a) }
		}
	}
	cur, ok := t.at(t.cursor)
	t.relayout()
	// without ID SetItems keeps the cursor row, not its item
	if ok && !cur.group() && t.id == nil {
		t.SetCursor(cur.item)
	}
	return t
}

// Sorted returns the sorted column and its direction; -1 when unsorted.
func (t *Table[T]) Sorted() (int, SortDir) { return t.sortCol, t.sortDir }

// cycle moves column col on from unsorted to ascending to descending.
func (t *Table[T]) cycle(col int) {
	switch {
	case col != t.sortCol:
		t.SortBy(col, SortAsc)
	case t.sortDir == SortAsc:
		t.SortBy(col, SortDesc)
	default:
		t.SortBy(-1, SortNone)
	}
}

// step sorts in direction dir: a column sorted the other way turns, else
// the next sortable column is sorted; after the last, the items are unsorted.
func (t *Table[T]) step(dir SortDir) {
	if t.sortCol >= 0 && t.sortDir != dir {
		t.SortBy(t.sortCol, dir)
		return
	}
	for i := t.sortCol + 1; i < len(t.Columns); i++ {
		if t.Columns[i].Compare != nil {
			t.SortBy(i, dir)
			return
		}
	}
	t.SortBy(-1, SortNone)
}

// columnAt returns the column under header x, or -1.
func (t *Table[T]) columnAt(x int) int {
	x -= t.lead(0) + 1
	for i, w := range t.ws {
		if w == 0 {
			continue
		}
		if x >= 0 && x < w {
			return i
		}
		x -= w + 1
	}
	return -1
}

// widths resolves the column sizes in w cells, a space apart.
func (t *Table[T]) widths(st *theme.Styles, sizes []layout.Size, w int) []int {
	return layout.Resolve(sizes, w, 1, func(i, _ int) int { return t.fit(st, i) })
}

// sizes is the size of each column, unset as [AutoWidth].
func (t *Table[T]) sizes() []layout.Size {
	sizes := make([]layout.Size, len(t.Columns))
	for i, col := range t.Columns {
		sizes[i] = col.Size
		if sizes[i].IsZero() {
			sizes[i] = AutoWidth()
		}
	}
	return sizes
}

// NaturalWidth is the width the table takes over the measured items without
// growing columns, checkboxes and padding included; Flex columns take none.
func (t *Table[T]) NaturalWidth(st *theme.Styles) int {
	sizes := t.sizes()
	for i := range sizes {
		sizes[i] = sizes[i].Grow(0)
	}
	w, shown := 0, 0
	for _, cw := range t.widths(st, sizes, math.MaxInt32) {
		if cw > 0 {
			w += cw
			shown++
		}
	}
	return t.lead(0) + 2 + w + max(0, shown-1)
}

// fit is the width of the title and the widest value of column i.
func (t *Table[T]) fit(st *theme.Styles, i int) int {
	if t.fitFor != &t.Columns[0] || len(t.fits) != len(t.Columns) {
		t.fits = slices.Repeat([]int{-1}, len(t.Columns))
		t.fitFor = &t.Columns[0]
	}
	if t.fits[i] >= 0 {
		return t.fits[i]
	}
	col := t.Columns[i]
	w := ansi.StringWidth(col.Title.String())
	if col.Compare != nil {
		w += 2
	}
	for _, it := range t.measured {
		w = max(w, ansi.StringWidth(cell(st, col, it)))
	}
	t.fits[i] = w
	return w
}

func cell[T any](st *theme.Styles, col Column[T], t T) string {
	if col.Cell != nil {
		return col.Cell(st, t)
	}
	return col.Value(t)
}

// cells joins the values a space apart; columns of width 0 are left out.
func cells(values []string, ws []int) string {
	parts := make([]string, 0, len(values))
	for i, v := range values {
		if ws[i] == 0 {
			continue
		}
		v = ansi.Truncate(v, ws[i], "…")
		parts = append(parts, v+strings.Repeat(" ", max(0, ws[i]-ansi.StringWidth(v))))
	}
	return strings.Join(parts, " ")
}

func (t *Table[T]) Render(c *kit.Ctx, w, h int) string {
	ws := t.widths(c.Theme(), t.sizes(), max(0, w-t.lead(0)-2))
	t.ws = ws
	titles := make([]string, len(t.Columns))
	for i, col := range t.Columns {
		titles[i] = col.Title.String()
		if i == t.sortCol {
			arrow := "▲"
			if t.sortDir == SortDesc {
				arrow = "▼"
			}
			titles[i] = ansi.Truncate(titles[i], max(0, ws[i]-2), "…") + " " + arrow
		}
	}
	lines := []string{strings.Repeat(" ", t.lead(0)) + c.Theme().Title.Render(" "+cells(titles, ws)+" ")}
	values := make([]string, len(t.Columns))
	lines = append(lines, t.lines(c, w, h-1, func(i, _ int) string {
		for j, col := range t.Columns {
			values[j] = cell(c.Theme(), col, t.items[i])
		}
		return cells(values, ws)
	})...)
	return lipgloss.NewStyle().MaxWidth(w).Render(strings.Join(lines, "\n"))
}

func (t *Table[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if ev.Kind == kit.MouseClick && ev.Button == tea.MouseLeft && ev.Y == 0 {
		if col := t.columnAt(ev.X); col >= 0 && t.Columns[col].Compare != nil {
			t.cycle(col)
			return true, nil
		}
		return false, nil
	}
	return t.mouse(c, ev, 1)
}
