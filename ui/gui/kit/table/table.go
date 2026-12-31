// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package table is a typed list of records: sort by clicking a header,
// search, single or multi selection with a checkbox, opening with Enter or a
// click on the row, a menu per row and optional grouping. Only the rows in sight are
// built, so it copes with thousands.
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
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Column is a column of a [Table].
type Column[R any] struct {
	ID, Title string
	// Text is the cell's text, which the search looks through.
	Text func(R) string
	// Sub, if set, is a quieter second line.
	Sub func(R) string
	// Tags, if set, shows tags instead of Text, as many as fit.
	Tags func(R) []Chip
	// Compare orders by something other than the text, such as a time;
	// nil sorts by the text.
	Compare func(a, b R) int
	// Width is what the column needs; 0 takes a default.
	Width float32
	// Fill makes this column take the room the others leave; without one
	// the first column does.
	Fill bool
	// Icon, one of the stage package, stands for the title of a column of
	// short numbers where there is little room; the title is its tooltip.
	Icon string
	// Rank tells what goes first where the window is too narrow: the
	// column with the highest rank. Rank 0 always stays. If the filling one
	// goes, the first takes its place.
	Rank int
	// Hidden columns show once the user picks them.
	Hidden bool
	// Look, if set, makes a record's cell stand out.
	Look func(R) Look
	// Tip, if set, is what a tooltip says about a cell, such as the exact time
	// of one that is "4 days"; the search looks through it, too.
	Tip func(R) string
}

// Look is how a cell stands out: a dot in Color, see [kit.Hue], or its text
// in Tone, Pill as a badge.
type Look struct {
	Color string
	Tone  kit.Tone
	Pill  bool
	Bold  bool
}

// Chip is a tag in Color, see [kit.Hue].
type Chip struct {
	Text, Color string
}

// GroupKey is a group on one level: Text names it; Last sorts it after the
// others, e.g. "untagged"; Color is that of its dot.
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

// line is a row of the table: a record or, with a group, the header of one.
type line[R any] struct {
	r     R
	key   string
	path  []GroupKey
	group bool
	count int
}

// id names a line: the record in its group, or the group.
func (l line[R]) id() string { return l.key + pathID(l.path) }

func pathID(path []GroupKey) string {
	var b strings.Builder
	for _, g := range path {
		b.WriteString(rowSep + g.Text)
	}
	return b.String()
}

// rowSep joins a record's key and group path into a line's ID.
const rowSep = "\x1f"

// Table shows records of type R. It keeps the items, the order, the search
// and the selection between frames; only the frame thread may use it.
type Table[R any] struct {
	id         string
	key        func(R) string
	cols       []Column[R]
	multi      bool
	maxHeight  float32
	empty      string
	onActivate func(*gg.Window, R)
	onSelect   func(*gg.Window, []R)
	menu       func([]R) []stage.Item
	grouping   *Grouping[R]

	all    []R
	search string
	// ordered keeps the order of the items; top is set to scroll there
	ordered, top bool
	// sortBy is a column's ID, "" for the order of the items
	sortBy string
	desc   bool
	// the order when it was shown first
	firstSort string
	firstDesc bool
	shown     bool
	// selected are the keys of the selected records; grouped, a record has
	// a line in each of its groups
	selected map[string]bool
	// active is the ID of the line the keyboard is on, anchor that where a
	// range starts
	active, anchor string
	// lines are what is shown of all; visible are its records, each once
	lines   []line[R]
	visible []R
	stale   bool
	// leave is set until the next refresh, leaving what is on its way out
	leave   bool
	leaving []gone[R]
	// closing is set once they have begun to close
	closing bool
	// hidden are the columns not shown, closed the groups
	hidden, closed map[string]bool
	// menuAt is the line with the open menu
	menuAt string
	// opened is the key of the record whose details show, "" for none; with
	// details a click on a row sets it
	opened  string
	details bool
}

// New is a table with the ID id; key identifies a record and must be unique
// among the items.
func New[R any](id string, key func(R) string, cols ...Column[R]) *Table[R] {
	t := &Table[R]{id: id, key: key, cols: cols, selected: map[string]bool{}, hidden: map[string]bool{}, closed: map[string]bool{}, stale: true}
	for _, c := range cols {
		if c.Hidden {
			t.hidden[c.ID] = true
		}
	}
	return t
}

// Multi allows selecting several records, also with checkboxes.
func (t *Table[R]) Multi() *Table[R] { t.multi = true; return t }

// MaxHeight makes the table as high as its rows need, up to h.
func (t *Table[R]) MaxHeight(h float32) *Table[R] { t.maxHeight = h; return t }

// Empty is shown while there are no rows.
func (t *Table[R]) Empty(text string) *Table[R] { t.empty = text; return t }

// OnActivate runs fn for a record opened with Enter or a click on its row.
func (t *Table[R]) OnActivate(fn func(*gg.Window, R)) *Table[R] { t.onActivate = fn; return t }

// Details makes a click on a row mark its record as [Table.Opened] instead of
// activating it; the selection stays as it is.
func (t *Table[R]) Details(on bool) { t.details = on }

// Opened is the record whose details are to show. Selecting others ends it.
func (t *Table[R]) Opened() (r R, ok bool) {
	for _, r := range t.Visible() {
		if t.opened != "" && t.key(r) == t.opened {
			return r, true
		}
	}
	return r, false
}

// Close ends showing the details.
func (t *Table[R]) Close() { t.opened = "" }

// OnSelect runs fn with the selected records whenever the selection changes.
func (t *Table[R]) OnSelect(fn func(*gg.Window, []R)) *Table[R] { t.onSelect = fn; return t }

// Menu offers what fn returns for the selected records, on a right click and
// a button at the end of each row.
func (t *Table[R]) Menu(fn func([]R) []stage.Item) *Table[R] { t.menu = fn; return t }

// Search shows only the records with text in one of their cells or tags,
// ignoring case.
func (t *Table[R]) Search(text string) { t.search, t.stale = text, true }

// SortBy orders by the column col, descending if desc; "" keeps the order of
// the items.
func (t *Table[R]) SortBy(col string, desc bool) { t.sortBy, t.desc, t.stale = col, desc, true }

// Ordered keeps the order of the items: the columns do not sort them.
func (t *Table[R]) Ordered() *Table[R] { t.ordered = true; return t }

// Matches reports whether [Table.Search] for text shows r. It may run off the
// frame thread.
func (t *Table[R]) Matches(r R, text string) bool {
	needle := strings.ToLower(text)
	return needle == "" || slices.ContainsFunc(t.cols, func(c Column[R]) bool {
		return strings.Contains(strings.ToLower(c.text(r)), needle) || c.Sub != nil && strings.Contains(strings.ToLower(c.Sub(r)), needle)
	})
}

// Top scrolls to the first row.
func (t *Table[R]) Top() { t.top = true }

// GroupBy groups the records by g; nil shows them ungrouped.
func (t *Table[R]) GroupBy(g *Grouping[R]) {
	t.grouping, t.closed, t.stale = g, map[string]bool{}, true
}

// ColumnsID is the ID of [Table.Columns], OrderID that of [Table.Sorting] for the table with
// the ID id.
func ColumnsID(id string) string { return id + "_columns" }

// OrderID is described with [ColumnsID].
func OrderID(id string) string { return id + "_sort" }

// Columns has the columns to show, called label. The first one always stays.
func (t *Table[R]) Columns(label string) stage.Picker {
	p := stage.Picker{ID: ColumnsID(t.id), Label: label, Many: true}
	for _, c := range t.cols[min(1, len(t.cols)):] {
		p.Options = append(p.Options, stage.Option{Value: c.ID, Label: c.Title})
		if !t.hidden[c.ID] {
			p.Values = append(p.Values, c.ID)
		}
	}
	p.Pick = func(_ *gg.Window, ids []string) {
		for _, c := range t.cols[min(1, len(t.cols)):] {
			t.hidden[c.ID] = !slices.Contains(ids, c.ID)
		}
	}
	return p
}

// Sorting has the columns to sort by, called label; the one it is sorted by
// turns the order around.
func (t *Table[R]) Sorting(label string) stage.Picker {
	p := stage.Picker{ID: OrderID(t.id), Label: label, Values: []string{t.sortBy}, Pick: func(_ *gg.Window, vs []string) {
		t.SortBy(vs[0], vs[0] == t.sortBy && !t.desc)
	}}
	for _, c := range t.cols {
		o := stage.Option{Value: c.ID, Label: c.Title}
		if c.ID == t.sortBy {
			o.Icon = stage.IconUp
			if t.desc {
				o.Icon = stage.IconDown
			}
		}
		p.Options = append(p.Options, o)
	}
	return p
}

// ResetView shows the columns and the order the table began with.
func (t *Table[R]) ResetView() {
	for _, c := range t.cols {
		t.hidden[c.ID] = c.Hidden
	}
	t.SortBy(t.firstSort, t.firstDesc)
}

// gone is a line that is no more, shown until it has closed; before is the
// index of the line it was in front of.
type gone[R any] struct {
	line[R]
	before int
}

// leaveMost is how many lines close at once; more are just gone.
const leaveMost = 12

// Leave lets what the next [Table.SetItems] no longer has close softly. It is
// for records that were deleted, not for what a filter hides.
func (t *Table[R]) Leave() { t.leave = t.shown }

// away finds the lines of was that are gone.
func (t *Table[R]) away(was []line[R]) {
	at := make(map[string]int, len(t.lines))
	for i, l := range t.lines {
		at[l.id()] = i
	}
	before := 0
	for _, l := range was {
		if i, ok := at[l.id()]; ok {
			before = i + 1
			continue
		}
		t.leaving = append(t.leaving, gone[R]{l, before})
	}
	if len(t.leaving) > leaveMost || len(t.lines) == 0 {
		t.leaving = nil
	}
	slices.SortStableFunc(t.leaving, func(a, b gone[R]) int { return a.before - b.before })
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

// Items are all records, whether the search shows them or not.
func (t *Table[R]) Items() []R { return t.all }

// Visible are the records the search lets through, in the shown order, each
// once. Those in a closed group count.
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
	t.active, t.anchor, t.opened = "", "", ""
	if len(keys) > 0 {
		t.refresh()
		for _, l := range t.lines {
			if !l.group && l.key == keys[0] {
				t.active, t.anchor = l.id(), l.id()
				break
			}
		}
	}
}

func (c Column[R]) text(r R) string {
	if c.Tags != nil {
		var names []string
		for _, tag := range c.Tags(r) {
			names = append(names, tag.Text)
		}
		return strings.Join(names, "\n")
	}
	text := c.Text(r)
	if c.Tip != nil {
		text += "\n" + c.Tip(r)
	}
	return text
}

// refresh applies the search, the order and the grouping to the items when
// one of them changed.
func (t *Table[R]) refresh() {
	if !t.stale {
		return
	}
	t.stale = false
	was, leave := t.lines, t.leave
	t.leave, t.leaving, t.closing = false, nil, false
	if leave {
		defer func() { t.away(was) }()
	}
	shown := slices.DeleteFunc(slices.Clone(t.all), func(r R) bool {
		return !t.Matches(r, t.search)
	})
	if i := slices.IndexFunc(t.cols, func(c Column[R]) bool { return c.ID == t.sortBy }); i >= 0 {
		c := t.cols[i]
		compare := c.Compare
		if compare == nil {
			compare = func(a, b R) int { return cmp.Compare(strings.ToLower(c.text(a)), strings.ToLower(c.text(b))) }
		}
		slices.SortStableFunc(shown, func(a, b R) int {
			if t.desc {
				return compare(b, a)
			}
			return compare(a, b)
		})
	}
	t.lines, t.visible = nil, nil
	if t.grouping == nil {
		t.visible = shown
		for _, r := range shown {
			t.lines = append(t.lines, line[R]{r: r, key: t.key(r)})
		}
		return
	}
	t.group(shown)
}

// group puts the records under the headers of their groups.
func (t *Table[R]) group(shown []R) {
	var all []line[R]
	for _, r := range shown {
		for _, path := range t.grouping.Paths(r) {
			all = append(all, line[R]{r: r, key: t.key(r), path: path})
		}
	}
	slices.SortStableFunc(all, func(a, b line[R]) int { return comparePaths(a.path, b.path) })
	seen, counts := map[string]bool{}, map[string]int{}
	for _, l := range all {
		if !seen[l.key] {
			seen[l.key] = true
			t.visible = append(t.visible, l.r)
		}
		for depth := range l.path {
			counts[pathID(l.path[:depth+1])]++
		}
	}
	last := ""
	for _, l := range all {
		closed := false
		for depth := range l.path {
			path := l.path[:depth+1]
			id := pathID(path)
			if !closed && id != last && !strings.HasPrefix(last, id+rowSep) {
				t.lines = append(t.lines, line[R]{path: path, group: true, count: counts[id]})
			}
			closed = closed || t.closed[id]
		}
		last = pathID(l.path)
		if !closed {
			t.lines = append(t.lines, l)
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

func (t *Table[R]) toggleGroup(path []GroupKey) {
	id := pathID(path)
	t.closed[id], t.stale = !t.closed[id], true
}

// at is the index of the line id, -1 if it is not shown.
func (t *Table[R]) at(id string) int {
	return slices.IndexFunc(t.lines, func(l line[R]) bool { return l.id() == id })
}

func (t *Table[R]) changed(w *gg.Window) {
	if t.onSelect != nil {
		t.onSelect(w, t.Selected())
	}
}

// pick takes a click or key on line i: it selects the record alone, with
// toggle besides the others, or with extend all from the last one picked.
func (t *Table[R]) pick(w *gg.Window, i int, toggle, extend bool) {
	l := t.lines[i]
	t.active = l.id()
	if l.group {
		return
	}
	t.opened = ""
	from := t.at(t.anchor)
	switch {
	case t.multi && extend && from >= 0:
		t.selected = map[string]bool{}
		for _, x := range t.lines[min(from, i) : max(from, i)+1] {
			if !x.group {
				t.selected[x.key] = true
			}
		}
	case t.multi && toggle:
		if t.anchor = t.active; t.selected[l.key] {
			delete(t.selected, l.key)
		} else {
			t.selected[l.key] = true
		}
	default:
		t.selected, t.anchor = map[string]bool{l.key: true}, t.active
	}
	t.changed(w)
}

// pickAll selects every visible record, or none if they are.
func (t *Table[R]) pickAll(w *gg.Window) {
	t.opened = ""
	if len(t.Selected()) == len(t.visible) {
		t.selected = map[string]bool{}
	} else {
		for _, r := range t.visible {
			t.selected[t.key(r)] = true
		}
	}
	t.changed(w)
}
