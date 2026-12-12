// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
)

type mods struct{ ctrl, shift bool }

func modsOf(m tea.KeyMod) mods { return mods{m.Contains(tea.ModCtrl), m.Contains(tea.ModShift)} }

const doubleClick = 400 * time.Millisecond

// MultiList is a scrollable list with multiselect. Every input is a click
// on an entry with ctrl/shift modifiers (see pick); keys act on the entry
// they move to or on the cursor. Enter or a double click selects.
type MultiList[T any] struct {
	Items    []T
	Label    func(T) string
	Cursor   int
	OnSelect func(c *kit.Ctx, items []T) tea.Cmd
	kit.Disableable

	sel []bool
	// base is the selection when the anchor was set; added ranges join it
	base       []bool
	anchor     int
	offset     int
	lastHeight int
	dragging   bool
	dragAdd    bool
	lastClick  time.Time
	lastRow    int
}

func NewMultiList[T any](items []T, label func(T) string, onSelect func(c *kit.Ctx, items []T) tea.Cmd) *MultiList[T] {
	return &MultiList[T]{Items: items, Label: label, OnSelect: onSelect}
}

// SetItems replaces the items and clears the selection.
func (l *MultiList[T]) SetItems(items []T) {
	l.Items = items
	l.sel = nil
	l.fit()
}

// fit keeps the selection state in step with Items.
func (l *MultiList[T]) fit() {
	if len(l.sel) != len(l.Items) {
		l.sel = make([]bool, len(l.Items))
		l.base = make([]bool, len(l.Items))
		l.anchor = 0
	}
	l.Cursor = max(0, min(len(l.Items)-1, l.Cursor))
	l.anchor = max(0, min(len(l.Items)-1, l.anchor))
}

func (l *MultiList[T]) IsSelected(i int) bool {
	return i >= 0 && i < len(l.sel) && len(l.sel) == len(l.Items) && l.sel[i]
}

func (l *MultiList[T]) SelectedIndexes() []int {
	var is []int
	for i := range l.Items {
		if l.IsSelected(i) {
			is = append(is, i)
		}
	}
	return is
}

// Selected returns the selected items in list order.
func (l *MultiList[T]) Selected() []T {
	var items []T
	for _, i := range l.SelectedIndexes() {
		items = append(items, l.Items[i])
	}
	return items
}

func (l *MultiList[T]) SetSelected(i int, on bool) {
	l.fit()
	if i < 0 || i >= len(l.sel) {
		return
	}
	l.sel[i] = on
	l.base = slices.Clone(l.sel)
}

func (l *MultiList[T]) SelectAll() {
	l.fit()
	for i := range l.sel {
		l.sel[i] = true
	}
	l.base = slices.Clone(l.sel)
}

func (l *MultiList[T]) ClearSelection() {
	l.fit()
	clear(l.sel)
	clear(l.base)
}

// moveTo puts the cursor on i, clamped; false for an empty list.
func (l *MultiList[T]) moveTo(i int) bool {
	l.fit()
	if len(l.Items) == 0 {
		return false
	}
	l.Cursor = max(0, min(len(l.Items)-1, i))
	return true
}

func (l *MultiList[T]) selectOnly() {
	clear(l.sel)
	l.sel[l.Cursor] = true
}

func (l *MultiList[T]) toggle() { l.sel[l.Cursor] = !l.sel[l.Cursor] }

func (l *MultiList[T]) setAnchor() {
	l.anchor = l.Cursor
	l.base = slices.Clone(l.sel)
}

// selectRange selects anchor..cursor, added to the selection at the anchor
// or replacing it.
func (l *MultiList[T]) selectRange(add bool) {
	lo, hi := min(l.anchor, l.Cursor), max(l.anchor, l.Cursor)
	for j := range l.sel {
		l.sel[j] = (add && l.base[j]) || (j >= lo && j <= hi)
	}
}

// pick is a click on i: plain selects only i, ctrl toggles it, shift
// selects anchor..i, ctrl+shift adds anchor..i.
func (l *MultiList[T]) pick(i int, m mods) {
	if !l.moveTo(i) {
		return
	}
	switch {
	case m.shift:
		l.selectRange(m.ctrl)
	case m.ctrl:
		l.toggle()
		l.setAnchor()
	default:
		l.selectOnly()
		l.setAnchor()
	}
}

// nav moves to i like a click, except that ctrl alone only moves the cursor.
func (l *MultiList[T]) nav(i int, m mods) {
	if m.ctrl && !m.shift {
		l.moveTo(i)
		return
	}
	l.pick(i, m)
}

func (l *MultiList[T]) submit(c *kit.Ctx) tea.Cmd {
	if l.OnSelect == nil {
		return nil
	}
	return l.OnSelect(c, l.Selected())
}

func (l *MultiList[T]) page() int { return max(1, l.lastHeight) }

func (l *MultiList[T]) Bindings(c *kit.Ctx) []kit.Binding {
	// keys at the cursor click it; space counts as ctrl+enter
	at := func(m mods) func(*kit.Ctx) tea.Cmd {
		return func(*kit.Ctx) tea.Cmd { l.pick(l.Cursor, m); return nil }
	}
	step := func(d func() int, m mods) func(*kit.Ctx) tea.Cmd {
		return func(*kit.Ctx) tea.Cmd { l.nav(l.Cursor+d(), m); return nil }
	}
	up := func() int { return -1 }
	down := func() int { return 1 }

	bs := []kit.Binding{
		{Key: keys.Up(), Do: step(up, mods{})},
		{Key: keys.Down(), Do: step(down, mods{})},
		{Key: keys.Extend()}, // documents the shift+arrow bindings below
		{Key: keys.Toggle(), Do: at(mods{ctrl: true})},
		{Key: keys.ExtendAdd(), Do: at(mods{ctrl: true, shift: true})},
		{Key: keys.SelectAll(), Do: func(*kit.Ctx) tea.Cmd { l.SelectAll(); return nil }},
		{Key: key.NewBinding(key.WithKeys("shift+space")), Do: at(mods{ctrl: true, shift: true}), Hidden: true},
		{Key: key.NewBinding(key.WithKeys("ctrl+enter")), Do: at(mods{ctrl: true}), Hidden: true},
		{Key: key.NewBinding(key.WithKeys("shift+enter")), Do: at(mods{shift: true}), Hidden: true},
		{Key: keys.Select(), Do: l.submit},
	}
	// letter is an extra key without modifiers
	moves := []struct {
		key, letter string
		d           func() int
	}{
		{"up", "k", up},
		{"down", "j", down},
		{"pgup", "b", func() int { return -l.page() }},
		{"pgdown", "f", func() int { return l.page() }},
		{"home", "g", func() int { return -len(l.Items) }},
		{"end", "G", func() int { return len(l.Items) }},
	}
	for _, p := range []struct {
		prefix string
		m      mods
	}{{"", mods{}}, {"ctrl+", mods{ctrl: true}}, {"shift+", mods{shift: true}}, {"ctrl+shift+", mods{true, true}}} {
		for _, mv := range moves {
			ks := []string{p.prefix + mv.key}
			if p.prefix == "" {
				ks = append(ks, mv.letter)
			}
			bs = append(bs, kit.Binding{Key: key.NewBinding(key.WithKeys(ks...)), Do: step(mv.d, p.m), Hidden: true})
		}
	}
	return bs
}

func (l *MultiList[T]) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	l.lastHeight = h
	if l.Cursor < l.offset {
		l.offset = l.Cursor
	}
	if l.Cursor >= l.offset+h {
		l.offset = l.Cursor - h + 1
	}
	l.offset = max(0, min(l.offset, len(l.Items)-h))

	end := min(len(l.Items), l.offset+h)
	lines := make([]string, 0, max(0, end-l.offset))
	focused, disabled := c.Focused(), c.Disabled()
	for i := l.offset; i < end; i++ {
		mark := " "
		if i == l.Cursor && focused {
			mark = "›"
		}
		text := mark + l.Label(l.Items[i]) + " "
		switch {
		case l.IsSelected(i) && focused:
			text = st.Selected.Render(text)
		case l.IsSelected(i):
			text = st.SelectedParent.Render(text)
		case disabled:
			text = st.Muted.Render(text)
		}
		lines = append(lines, text)
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(strings.Join(lines, "\n"))
}

func (l *MultiList[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	switch ev.Kind {
	case kit.MouseWheel:
		switch ev.Button {
		case tea.MouseWheelUp:
			l.moveTo(l.Cursor - 1)
		case tea.MouseWheelDown:
			l.moveTo(l.Cursor + 1)
		}
		return true, nil
	case kit.MouseClick:
		i := l.offset + ev.Y
		if ev.Button != tea.MouseLeft || ev.Y < 0 || i >= len(l.Items) {
			return false, nil
		}
		m := modsOf(ev.Mod)
		now := time.Now()
		double := m == (mods{}) && i == l.lastRow && now.Sub(l.lastClick) < doubleClick
		l.lastClick, l.lastRow = now, i
		if m != (mods{}) || double {
			l.lastClick = time.Time{}
		}
		l.pick(i, m)
		l.dragging, l.dragAdd = !double, m.ctrl
		if double {
			return true, l.submit(c)
		}
		return true, nil
	case kit.MouseMotion:
		if !l.dragging {
			return false, nil
		}
		if ev.Button == tea.MouseNone {
			l.dragging = false
			return false, nil
		}
		l.pick(l.offset+max(0, min(l.lastHeight-1, ev.Y)), mods{ctrl: l.dragAdd, shift: true})
		return true, nil
	case kit.MouseRelease:
		if !l.dragging {
			return false, nil
		}
		l.dragging = false
		return true, nil
	}
	return false, nil
}
