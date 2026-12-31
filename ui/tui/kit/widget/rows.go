// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// GroupKey names a group on one level. The first title seen for a key wins.
type GroupKey struct {
	Key   string
	Title fmt.Stringer
	// Under, when set, puts the item into this group only beneath the
	// enclosing group with that key, e.g. the tag "os:debian" beneath the
	// prefix "os". An item needs a group beneath each of its outer ones; it
	// panics otherwise.
	Under string
}

// Group returns the groups of an item on one level, at least one; several
// show it in each of them. Put items without a natural group into one of
// your own, e.g. "untagged".
type Group[T any] func(T) []GroupKey

// groupSep joins the keys of a group path.
const groupSep = "\x1f"

// node is a group, or the root holding the top level.
type node struct {
	key, path string
	title     fmt.Stringer
	depth     int
	parent    *node
	kids      []kid
	sub       map[string]*node
	// items below, each once, in tree order
	items   []int
	checked int
}

// kid is a group (g set) or an item.
type kid struct {
	g    *node
	item int
}

func (n *node) child(gk GroupKey) *node {
	if c, ok := n.sub[gk.Key]; ok {
		return c
	}
	c := &node{
		key:    gk.Key,
		path:   n.path + groupSep + gk.Key,
		title:  gk.Title,
		depth:  n.depth + 1,
		parent: n,
	}
	if n.sub == nil {
		n.sub = map[string]*node{}
	}
	n.sub[gk.Key] = c
	n.kids = append(n.kids, kid{c, -1})
	return c
}

func (n *node) name() string {
	if n.title != nil {
		return n.title.String()
	}
	return n.key
}

// row is a displayed line: the group g (item < 0) or an item inside g.
type row struct {
	item int
	g    *node
}

func (w row) group() bool { return w.item < 0 }

func (w row) depth() int {
	if w.group() {
		return w.g.depth
	}
	return w.g.depth + 1
}

// parent is the group holding the row.
func (w row) parent() *node {
	if w.group() {
		return w.g.parent
	}
	return w.g
}

// drag gives the rows from start to the pointer (last) the state the start
// row got; rows left behind return to base, the checks before the drag.
type drag struct {
	start, last int
	base        []bool
	on          bool
}

// Scroll decides where the cursor stays when the rows do not fit.
type Scroll struct {
	margin int
	paged  bool
}

// ScrollEdge scrolls as little as possible: the cursor stops at the edge.
func ScrollEdge() Scroll { return Scroll{} }

// ScrollMargin keeps n rows above and below the cursor visible.
func ScrollMargin(n int) Scroll { return Scroll{margin: max(0, n)} }

// ScrollCenter keeps the cursor in the middle, except near the ends.
func ScrollCenter() Scroll { return Scroll{margin: math.MaxInt} }

// ScrollPaged turns whole pages: the view moves when the cursor leaves it.
func ScrollPaged() Scroll { return Scroll{paged: true} }

// Offset is the first visible line of a view h lines high over total lines,
// moved from offset so the target lines [top, top+height) show as the mode
// asks.
func (s Scroll) Offset(offset, top, height, h, total int) int {
	if s.paged {
		offset = top / max(1, h) * h
		if top+height > offset+h {
			offset = top
		}
		return offset
	}
	m := min(s.margin, max(0, (h-height)/2))
	offset = min(offset, top-m)
	offset = max(offset, top+height-h+m)
	return max(0, min(offset, total-h))
}

// rows is the engine of [List] and [Table]: items, optionally grouped into a
// tree, shown as rows with a cursor and, with Multi, checkboxes. Checked
// state belongs to the item, so all rows of an item share it.
//
// E is the widget embedding it, so the chain methods return it.
type rows[E any, T any] struct {
	kit.Disableable
	self       *E
	multi      bool
	toggles    bool
	id         func(T) string
	onActivate func(c *kit.Ctx, items []T) tea.Cmd
	activate   *key.Binding
	onCheck    func()
	scrolling  Scroll
	// sorter orders the items within each group; nil keeps their order
	sorter func(a, b T) int

	// flatGroups draws no tree lines: items stay unindented and the highlight
	// of group rows spans the width (tables)
	flatGroups bool
	// typing leaves the printable keys to a parent that types
	typing    bool
	items     []T
	groups    []Group[T]
	checked   []bool
	nChecked  int
	root      *node
	memberOf  [][]*node
	flat      []row
	collapsed map[string]bool
	cursor    int
	offset    int
	height    int
	drag      *drag
}

// SetItems replaces the items. Checked state and the cursor item are kept
// through ID; without it the checks are cleared. A drag goes on as long as
// the items are the same ones in the same order.
func (r *rows[E, T]) SetItems(items []T) {
	keep := r.checkedIDs()
	cur, had := r.rowKey(r.cursor)
	drag := r.drag
	if r.id == nil || !slices.EqualFunc(r.items, items, func(a, b T) bool { return r.id(a) == r.id(b) }) {
		drag = nil
	}

	r.items = items
	r.rebuild()
	if keep != nil {
		for i, it := range items {
			if keep[r.id(it)] {
				r.set(i, true)
			}
		}
	}
	r.flatten()
	if had {
		if k := slices.IndexFunc(r.flat, func(w row) bool { return r.keyOf(w) == cur }); k >= 0 {
			r.cursor = k
		}
	}
	r.move(r.cursor)
	r.drag = drag
}

// Show replaces the items like SetItems, with a subset of them such as a
// search result; Items then returns the shown ones. A [Table] keeps the
// column widths of the SetItems items, so items not among them may be cut.
func (r *rows[E, T]) Show(items []T) {
	// rows.SetItems, not Table's: no measuring
	r.SetItems(items)
}

// Multi shows checkboxes; enter then activates the checked items.
func (r *rows[E, T]) Multi(on bool) *E { r.multi = on; return r.self }

// Toggles makes enter and a click anywhere on a row flip its checkbox, for
// Multi rows without OnActivate.
func (r *rows[E, T]) Toggles(on bool) *E { r.toggles = on; return r.self }

// IsMulti reports whether checkboxes are shown.
func (r *rows[E, T]) IsMulti() bool { return r.multi }

// ID keeps the checked items and the cursor across SetItems.
func (r *rows[E, T]) ID(fn func(T) string) *E { r.id = fn; return r.self }

// OnActivate runs on enter or a click; nil makes the rows read-only.
// Without Multi it gets exactly one item.
func (r *rows[E, T]) OnActivate(fn func(c *kit.Ctx, items []T) tea.Cmd) *E {
	r.onActivate = fn
	return r.self
}

// ActivateKey names what enter does in the help; the default is select.
func (r *rows[E, T]) ActivateKey(k key.Binding) *E { r.activate = &k; return r.self }

// OnCheck runs after the user changed checks: space, ctrl+a, a click or a
// drag. Checks set by the program do not call it.
func (r *rows[E, T]) OnCheck(fn func()) *E { r.onCheck = fn; return r.self }

// userChecked reports a change of checks made by the user.
func (r *rows[E, T]) userChecked() {
	if r.onCheck != nil {
		r.onCheck()
	}
}

// Scroll sets where the cursor stays when not all rows fit (default
// [ScrollEdge]).
func (r *rows[E, T]) Scroll(s Scroll) *E { r.scrolling = s; return r.self }

// Typing leaves the printable keys (j, k, g, space, ...) to a parent that
// types, e.g. a search; arrows, page keys and enter still work.
func (r *rows[E, T]) Typing(on bool) *E { r.typing = on; return r.self }

// Disable disables or enables the rows, like setting Disabled.
func (r *rows[E, T]) Disable(on bool) *E { r.Disabled = on; return r.self }

// Groups sets the group levels, outermost first, and keeps the checks.
func (r *rows[E, T]) Groups(groups ...Group[T]) *E {
	r.groups = groups
	r.relayout()
	return r.self
}

// relayout rebuilds the rows from the items and keeps the checks.
func (r *rows[E, T]) relayout() {
	old := r.checked
	r.SetItems(r.items)
	for i, on := range old {
		if on {
			r.set(i, true)
		}
	}
}

func (r *rows[E, T]) Items() []T { return r.items }

// Rows is the number of lines the items take, group rows included.
func (r *rows[E, T]) Rows() int { return len(r.flat) }

// Current returns the item under the cursor; false on a group row or when
// there are no items.
func (r *rows[E, T]) Current() (T, bool) {
	if w, ok := r.at(r.cursor); ok && !w.group() {
		return r.items[w.item], true
	}
	var zero T
	return zero, false
}

// CurrentItems returns the items of the cursor row: its item, or each item
// of a group once.
func (r *rows[E, T]) CurrentItems() []T {
	if w, ok := r.at(r.cursor); ok {
		return r.itemsAt(r.rowItems(w))
	}
	return nil
}

// SetCursor moves the cursor to the first visible row of item i.
func (r *rows[E, T]) SetCursor(i int) {
	if k := slices.IndexFunc(r.flat, func(w row) bool { return w.item == i }); k >= 0 {
		r.cursor = k
	}
}

// Checked returns the checked items, each once, in tree order.
func (r *rows[E, T]) Checked() []T { return r.itemsAt(r.checkedItems()) }

func (r *rows[E, T]) CheckedCount() int { return r.nChecked }

func (r *rows[E, T]) IsChecked(i int) bool { return i >= 0 && i < len(r.checked) && r.checked[i] }

func (r *rows[E, T]) SetChecked(i int, on bool) {
	if i >= 0 && i < len(r.checked) {
		r.set(i, on)
	}
}

func (r *rows[E, T]) CheckAll() {
	for i := range r.checked {
		r.set(i, true)
	}
}

func (r *rows[E, T]) ClearChecked() {
	for i := range r.checked {
		r.set(i, false)
	}
}

// SetCollapsed collapses or expands the group at path, one key per level.
func (r *rows[E, T]) SetCollapsed(collapsed bool, path ...string) {
	var p strings.Builder
	for _, k := range path {
		p.WriteString(groupSep)
		p.WriteString(k)
	}
	r.setCollapsed(p.String(), collapsed)
}

func (r *rows[E, T]) order() []int {
	if r.root == nil {
		return nil
	}
	return r.root.items
}

// checkedItems returns the indices of the checked items in tree order.
func (r *rows[E, T]) checkedItems() []int {
	var is []int
	for _, i := range r.order() {
		if r.checked[i] {
			is = append(is, i)
		}
	}
	return is
}

// checkedIDs returns the IDs of the checked items; nil without ID.
func (r *rows[E, T]) checkedIDs() map[string]bool {
	if r.id == nil {
		return nil
	}
	ids := map[string]bool{}
	for i, on := range r.checked {
		if on {
			ids[r.id(r.items[i])] = true
		}
	}
	return ids
}

func (r *rows[E, T]) itemsAt(is []int) []T {
	var items []T
	for _, i := range is {
		items = append(items, r.items[i])
	}
	return items
}

func (r *rows[E, T]) rebuild() {
	r.checked = make([]bool, len(r.items))
	r.nChecked = 0
	r.root = &node{depth: -1}
	r.memberOf = nil
	if len(r.groups) > 0 {
		r.memberOf = make([][]*node, len(r.items))
	}
	gks := make([][]GroupKey, len(r.groups))
	for i, it := range r.items {
		for l, g := range r.groups {
			if gks[l] = g(it); len(gks[l]) == 0 {
				panic(fmt.Sprintf("widget: group level %d returned no group for item %d", l, i))
			}
		}
		r.place(r.root, i, gks, 0)
	}
	if r.sorter != nil {
		r.sortKids(r.root)
	}
	stamp := 0
	r.gather(r.root, make([]int, len(r.items)), &stamp)
}

func (r *rows[E, T]) place(n *node, i int, gks [][]GroupKey, level int) {
	if level == len(gks) {
		n.kids = append(n.kids, kid{nil, i})
		return
	}
	var placed []string
	for _, gk := range gks[level] {
		if gk.Under != "" && gk.Under != n.key || slices.Contains(placed, gk.Key) {
			continue
		}
		placed = append(placed, gk.Key)
		r.place(n.child(gk), i, gks, level+1)
	}
	if len(placed) == 0 {
		panic(fmt.Sprintf("widget: group level %d has no group for item %d under %q", level, i, n.key))
	}
}

// sortKids orders the items of n and its groups; groups keep their order.
// A node holds either groups or items.
func (r *rows[E, T]) sortKids(n *node) {
	for _, k := range n.kids {
		if k.g != nil {
			r.sortKids(k.g)
		}
	}
	slices.SortStableFunc(n.kids, func(a, b kid) int {
		if a.g != nil || b.g != nil {
			return 0
		}
		return r.sorter(r.items[a.item], r.items[b.item])
	})
}

// gather fills the items of n and its groups, and memberOf.
func (r *rows[E, T]) gather(n *node, mark []int, stamp *int) {
	for _, k := range n.kids {
		if k.g != nil {
			r.gather(k.g, mark, stamp)
		}
	}
	*stamp++
	s := *stamp
	add := func(i int) {
		if mark[i] == s {
			return
		}
		mark[i] = s
		n.items = append(n.items, i)
		if n != r.root {
			r.memberOf[i] = append(r.memberOf[i], n)
		}
	}
	for _, k := range n.kids {
		if k.g == nil {
			add(k.item)
			continue
		}
		for _, i := range k.g.items {
			add(i)
		}
	}
}

func (r *rows[E, T]) flatten() {
	r.flat = r.flat[:0]
	r.flattenGroup(r.root)
}

func (r *rows[E, T]) flattenGroup(n *node) {
	for _, k := range n.kids {
		if k.g == nil {
			r.flat = append(r.flat, row{k.item, n})
			continue
		}
		r.flat = append(r.flat, row{-1, k.g})
		if !r.collapsed[k.g.path] {
			r.flattenGroup(k.g)
		}
	}
}

// keyOf identifies a row across SetItems; items only with ID.
func (r *rows[E, T]) keyOf(w row) string {
	switch {
	case w.group():
		return "g" + w.g.path
	case r.id != nil:
		return "i" + w.g.path + groupSep + r.id(r.items[w.item])
	}
	return ""
}

func (r *rows[E, T]) rowKey(k int) (string, bool) {
	w, ok := r.at(k)
	if !ok {
		return "", false
	}
	key := r.keyOf(w)
	return key, key != ""
}

func (r *rows[E, T]) at(k int) (row, bool) {
	if k < 0 || k >= len(r.flat) {
		return row{}, false
	}
	return r.flat[k], true
}

func (r *rows[E, T]) move(k int) { r.cursor = max(0, min(len(r.flat)-1, k)) }

func (r *rows[E, T]) set(i int, on bool) {
	if r.checked[i] == on {
		return
	}
	r.checked[i] = on
	d := 1
	if !on {
		d = -1
	}
	r.nChecked += d
	if r.memberOf != nil {
		for _, g := range r.memberOf[i] {
			g.checked += d
		}
	}
}

func (r *rows[E, T]) state(w row) Check {
	if !w.group() {
		return CheckOf(r.checked[w.item])
	}
	switch w.g.checked {
	case 0:
		return CheckOff
	case len(w.g.items):
		return CheckOn
	}
	return CheckPartial
}

func (r *rows[E, T]) rowItems(w row) []int {
	if w.group() {
		return w.g.items
	}
	return []int{w.item}
}

// toggle flips the box of row k and returns its new state.
func (r *rows[E, T]) toggle(k int) bool {
	w, ok := r.at(k)
	if !ok {
		return false
	}
	on := r.state(w) != CheckOn
	for _, i := range r.rowItems(w) {
		r.set(i, on)
	}
	return on
}

func (r *rows[E, T]) toggleAll() {
	if r.nChecked == len(r.items) {
		r.ClearChecked()
	} else {
		r.CheckAll()
	}
}

func (r *rows[E, T]) setCollapsed(path string, on bool) {
	if r.collapsed[path] == on {
		return
	}
	cur, had := r.at(r.cursor)
	if on {
		if r.collapsed == nil {
			r.collapsed = map[string]bool{}
		}
		r.collapsed[path] = true
	} else {
		delete(r.collapsed, path)
	}
	r.flatten()
	if !had {
		return
	}
	// a hidden cursor row moves up to its visible group
	for {
		if k := slices.Index(r.flat, cur); k >= 0 {
			r.cursor = k
			return
		}
		p := cur.parent()
		if p == nil || p == r.root {
			break
		}
		cur = row{-1, p}
	}
	r.move(r.cursor)
}

func (r *rows[E, T]) flipCollapsed(w row) { r.setCollapsed(w.g.path, !r.collapsed[w.g.path]) }

// left collapses an expanded group or goes to the parent group.
func (r *rows[E, T]) left() {
	w, ok := r.at(r.cursor)
	if !ok {
		return
	}
	if w.group() && !r.collapsed[w.g.path] {
		r.setCollapsed(w.g.path, true)
		return
	}
	if k := slices.Index(r.flat, row{-1, w.parent()}); k >= 0 {
		r.cursor = k
	}
}

// multiActive is a multiselect with an action: group rows activate their
// items instead of collapsing.
func (r *rows[E, T]) multiActive() bool { return r.multi && r.onActivate != nil }

// pick is enter or a title click on row k.
func (r *rows[E, T]) pick(c *kit.Ctx, k int) tea.Cmd {
	w, ok := r.at(k)
	if !ok {
		return nil
	}
	if w.group() && !r.multiActive() {
		r.flipCollapsed(w)
		return nil
	}
	return r.fire(c, r.rowItems(w))
}

func (r *rows[E, T]) pickCursor(c *kit.Ctx) tea.Cmd { return r.pick(c, r.cursor) }

// submit activates the checked items, or the cursor row if none is.
func (r *rows[E, T]) submit(c *kit.Ctx) tea.Cmd {
	if r.nChecked == 0 {
		return r.pickCursor(c)
	}
	return r.fire(c, r.checkedItems())
}

func (r *rows[E, T]) fire(c *kit.Ctx, is []int) tea.Cmd {
	if r.onActivate == nil || len(is) == 0 {
		return nil
	}
	return r.onActivate(c, r.itemsAt(is))
}

func (r *rows[E, T]) page() int { return max(1, r.height) }

func (r *rows[E, T]) bindings(*kit.Ctx) []kit.Binding {
	bs := []kit.Binding{
		{Key: keys.Up(), Do: act(func() { r.move(r.cursor - 1) })},
		{Key: keys.Down(), Do: act(func() { r.move(r.cursor + 1) })},
	}
	if r.multi {
		toggle := keys.Toggle()
		if r.toggles {
			toggle = keys.ToggleEnter()
		}
		bs = append(bs,
			kit.Binding{Key: toggle, Do: act(func() { r.toggle(r.cursor); r.userChecked() })},
			kit.Binding{Key: keys.SelectAll(), Do: act(func() { r.toggleAll(); r.userChecked() })},
		)
	}
	w, ok := r.at(r.cursor)
	collapsed := ok && w.group() && r.collapsed[w.g.path]
	switch {
	case r.multiActive():
		bs = append(bs, kit.Binding{Key: keys.Select(), Do: r.submit})
	case ok && w.group():
		desc := i18n.T("keys.collapse")
		if collapsed {
			desc = i18n.T("keys.expand")
		}
		enter := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", desc))
		bs = append(bs, kit.Binding{Key: enter, Do: r.pickCursor})
	case ok && r.onActivate != nil:
		k := keys.Select()
		if r.activate != nil {
			k = *r.activate
		}
		bs = append(bs, kit.Binding{Key: k, Do: r.pickCursor})
	}
	if ok && len(r.groups) > 0 {
		if collapsed {
			bs = append(bs, kit.Binding{Key: keys.Expand(), Do: act(func() { r.setCollapsed(w.g.path, false) })})
		}
		if (w.group() && !collapsed) || w.depth() > 0 {
			bs = append(bs, kit.Binding{Key: keys.Collapse(), Do: act(r.left)})
		}
	}
	bs = append(bs,
		kit.Binding{Key: keys.PageUp(), Do: act(func() { r.move(r.cursor - r.page()) }), Hidden: true},
		kit.Binding{Key: keys.PageDown(), Do: act(func() { r.move(r.cursor + r.page()) }), Hidden: true},
		kit.Binding{Key: keys.GotoTop(), Do: act(func() { r.move(0) }), Hidden: true},
		kit.Binding{Key: keys.GotoBottom(), Do: act(func() { r.move(len(r.flat) - 1) }), Hidden: true},
	)
	if r.typing {
		for i := range bs {
			bs[i].Key = withoutText(bs[i].Key)
		}
	}
	return bs
}

// arrows are the help texts of the arrow keys.
var arrows = map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}

// withoutText drops the keys of b that type a character.
func withoutText(b key.Binding) key.Binding {
	var kept, help []string
	for _, k := range b.Keys() {
		if len([]rune(k)) > 1 && k != "space" {
			kept = append(kept, k)
			help = append(help, cmp.Or(arrows[k], k))
		}
	}
	if len(kept) == len(b.Keys()) {
		return b
	}
	return key.NewBinding(key.WithKeys(kept...), key.WithHelp(strings.Join(help, "/"), b.Help().Desc))
}

// act turns f into a binding action without a command.
func act(f func()) func(*kit.Ctx) tea.Cmd {
	return func(*kit.Ctx) tea.Cmd { f(); return nil }
}

// lead is the width of checkbox and tree lines before a row's text.
func (r *rows[E, T]) lead(depth int) int {
	if r.multi {
		return 3 + 2*depth
	}
	return 2 * depth
}

// lines scrolls the cursor into h rows and renders them w wide; body draws
// item i in tw columns.
func (r *rows[E, T]) lines(c *kit.Ctx, w, h int, body func(i, tw int) string) []string {
	r.scroll(h)
	st := c.Theme()
	focused, disabled := c.Focused(), c.Disabled()
	end := min(len(r.flat), r.offset+max(0, h))
	out := make([]string, 0, max(0, end-r.offset))
	for k := r.offset; k < end; k++ {
		x := r.flat[k]
		d := x.depth()
		if r.flatGroups && !x.group() {
			d = 0
		}
		box := ""
		if r.multi {
			box = r.state(x).Box()
			if disabled {
				box = st.Muted.Render(box)
			}
		}
		sel := lipgloss.NewStyle()
		switch {
		case disabled:
			sel = st.Muted
		case k == r.cursor && focused:
			sel = st.Selected
		case k == r.cursor:
			sel = st.SelectedParent
		}
		tw := max(0, w-r.lead(d)-2)
		var text string
		if x.group() {
			text = r.groupText(x.g, st, sel, tw)
		} else {
			text = paint(sel, " "+body(x.item, tw)+" ")
		}
		out = append(out, box+st.Muted.Render(r.tree(d))+text)
	}
	return out
}

// scroll moves the offset so the cursor is within h rows.
func (r *rows[E, T]) scroll(h int) {
	r.height = h
	r.offset = r.scrolling.Offset(r.offset, r.cursor, 1, h, len(r.flat))
}

// groupText draws the fold mark and title of g; flat groups fill tw.
func (r *rows[E, T]) groupText(g *node, st *theme.Styles, sel lipgloss.Style, tw int) string {
	mark := "▾ "
	if r.collapsed[g.path] {
		mark = "▸ "
	}
	name := g.name()
	if s, ok := g.title.(Styled); ok {
		name = s.Styled(st)
	}
	title := ansi.Truncate(name, max(0, tw-2), "…")
	text := sel.Render(" "+mark) + paint(sel.Underline(true).Italic(true), title) + sel.Render(" ")
	if r.flatGroups {
		text += sel.Render(strings.Repeat(" ", max(0, tw-2-ansi.StringWidth(title))))
	}
	return text
}

func (r *rows[E, T]) tree(depth int) string {
	if r.flatGroups {
		return strings.Repeat("  ", depth)
	}
	return strings.Repeat(" │", depth)
}

// mouse handles events over the rows, which start top lines down.
func (r *rows[E, T]) mouse(c *kit.Ctx, ev kit.MouseEvent, top int) (bool, tea.Cmd) {
	switch ev.Kind {
	case kit.MouseWheel:
		switch ev.Button {
		case tea.MouseWheelUp:
			r.move(r.cursor - 1)
		case tea.MouseWheelDown:
			r.move(r.cursor + 1)
		}
		return true, nil
	case kit.MouseClick:
		return r.click(c, ev, top)
	case kit.MouseMotion:
		return r.dragMotion(ev, top), nil
	case kit.MouseRelease:
		dragging := r.drag != nil
		r.drag = nil
		return dragging, nil
	}
	return false, nil
}

func (r *rows[E, T]) click(c *kit.Ctx, ev kit.MouseEvent, top int) (bool, tea.Cmd) {
	k := r.offset + ev.Y - top
	if ev.Button != tea.MouseLeft || ev.Y < top || k >= len(r.flat) {
		return false, nil
	}
	r.cursor = k
	w := r.flat[k]
	lead := r.lead(w.depth())
	switch {
	case r.multi && (ev.X < 3 || r.toggles && !w.group()):
		base := slices.Clone(r.checked)
		r.drag = &drag{k, k, base, r.toggle(k)}
		r.userChecked()
	case w.group() && ev.X >= lead && ev.X <= lead+2:
		r.flipCollapsed(w)
	default:
		return true, r.pick(c, k)
	}
	return true, nil
}

// dragMotion follows the pointer during a drag and ends it once no button
// is held.
func (r *rows[E, T]) dragMotion(ev kit.MouseEvent, top int) bool {
	if r.drag == nil {
		return false
	}
	if ev.Button == tea.MouseNone {
		r.drag = nil
		return false
	}
	k := min(len(r.flat)-1, r.offset+max(0, min(r.height-1, ev.Y-top)))
	r.dragTo(k)
	r.cursor = k
	return true
}

// dragTo moves the end of the drag to row k.
func (r *rows[E, T]) dragTo(k int) {
	d := r.drag
	r.dragRange(d.last, func(i int) { r.set(i, d.base[i]) })
	d.last = k
	r.dragRange(k, func(i int) { r.set(i, d.on) })
	r.userChecked()
}

// dragRange calls f for the items of the rows from the drag start to k.
// Expanded groups other than the start are left to their item rows.
func (r *rows[E, T]) dragRange(k int, f func(i int)) {
	d := r.drag
	for j := min(d.start, k); j <= max(d.start, k); j++ {
		w := r.flat[j]
		if j != d.start && w.group() && !r.collapsed[w.g.path] {
			continue
		}
		for _, i := range r.rowItems(w) {
			f(i)
		}
	}
}
