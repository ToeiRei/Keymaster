// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
)

// Chips is a row of small labels wrapping onto further lines. The chip under
// the cursor is highlighted while focused and, if removable, shows a ×.
type Chips[T any] struct {
	Items  []T
	Label  func(T) string
	Cursor int
	// Removable lets del/backspace and a click on × remove a chip.
	Removable bool
	// Edit, when set, edits chip i on enter or a click on the highlighted chip.
	Edit func(c *kit.Ctx, i int) tea.Cmd
	// OnChange runs after a chip was removed.
	OnChange func(c *kit.Ctx) tea.Cmd
	zones    []chipZone
	tail     chipZone
}

// [Chips] implements [kit.Component]
var _ kit.Component = (*Chips[any])(nil)

// [Chips] implements [kit.Keyed]
var _ kit.Keyed = (*Chips[any])(nil)

// [Chips] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Chips[any])(nil)

// chipZone is a hit area on line y; xX is the × column or -1.
type chipZone struct {
	y, x0, x1, xX int
	lit           bool
}

func NewChips[T any](items []T, label func(T) string) *Chips[T] {
	return &Chips[T]{Items: items, Label: label, Removable: true}
}

// Move moves the cursor by d and reports false when it would leave the chips.
func (ch *Chips[T]) Move(d int) bool {
	i := ch.Cursor + d
	if i < 0 || i >= len(ch.Items) {
		return false
	}
	ch.Cursor = i
	return true
}

// Clamp keeps the cursor on a chip.
func (ch *Chips[T]) Clamp() { ch.Cursor = max(0, min(ch.Cursor, len(ch.Items)-1)) }

// RemoveAt removes chip i and keeps the cursor on a neighbour.
func (ch *Chips[T]) RemoveAt(i int) {
	if i < 0 || i >= len(ch.Items) {
		return
	}
	ch.Items = slices.Delete(ch.Items, i, i+1)
	if ch.Cursor > i || ch.Cursor >= len(ch.Items) {
		ch.Cursor--
	}
	ch.Clamp()
}

// Hit reports the chip at x, y and whether the click was on its ×; i is -1
// for none. tail reports a hit on the tail passed to [Chips.View].
func (ch *Chips[T]) Hit(x, y int) (i int, onX, tail bool) {
	for i, z := range ch.zones {
		if y == z.y && x >= z.x0 && x < z.x1 {
			return i, z.xX >= 0 && x >= z.xX, false
		}
	}
	t := ch.tail
	return -1, false, y == t.y && x >= t.x0 && x < t.x1
}

// Lit reports whether chip i was highlighted in the last view.
func (ch *Chips[T]) Lit(i int) bool { return i >= 0 && i < len(ch.zones) && ch.zones[i].lit }

// View lays the chips out in width w, highlighting the cursor chip if
// highlight is set. tail (one line, e.g. an input or a button) follows the
// last chip.
func (ch *Chips[T]) View(c *kit.Ctx, w int, highlight bool, tail string) string {
	st := c.Theme()
	w = max(w, 1)
	ch.zones = ch.zones[:0]
	var lines []string
	var line strings.Builder
	// x is the cell, base the cell without the ×. Lines break on base with
	// room for the × reserved, so highlighting never moves a chip or the tail
	// to another line.
	x, base, y := 0, 0, 0
	reserve := 0
	if ch.Removable && len(ch.Items) > 0 {
		reserve = xWidth
	}
	place := func(s string, extra int) int {
		sw := lipgloss.Width(s)
		if base > 0 && base+1+sw-extra > w-reserve {
			lines = append(lines, line.String())
			line.Reset()
			x, base = 0, 0
			y++
		}
		if x > 0 {
			line.WriteString(" ")
			x++
			base++
		}
		x0 := x
		line.WriteString(s)
		x += sw
		base += sw - extra
		return x0
	}
	for i, it := range ch.Items {
		lit := highlight && i == ch.Cursor
		suffix := ""
		if lit && ch.Removable {
			suffix = " ×"
		}
		text := " " + ansi.Truncate(ch.Label(it), max(1, w-2-reserve), "…") + suffix + " "
		style := st.Chip
		if lit {
			style = st.ChipFocused
		}
		tw := ansi.StringWidth(text)
		x0 := place(style.Render(text), ansi.StringWidth(suffix))
		xX := -1
		if suffix != "" {
			xX = x0 + tw - 2
		}
		ch.zones = append(ch.zones, chipZone{y, x0, x0 + tw, xX, lit})
	}
	ch.tail = chipZone{-1, 0, 0, -1, false}
	if tail != "" {
		x0 := place(tail, 0)
		ch.tail = chipZone{y, x0, x0 + lipgloss.Width(tail), -1, false}
	}
	if line.Len() > 0 || len(lines) == 0 {
		lines = append(lines, line.String())
	}
	return strings.Join(lines, "\n")
}

// xWidth is the room " ×" takes in a highlighted chip.
const xWidth = 2

// NaturalWidth is the width of all chips on one line, with room for the ×.
func (ch *Chips[T]) NaturalWidth() int {
	if len(ch.Items) == 0 {
		return 0
	}
	w := -1
	for _, it := range ch.Items {
		w += ansi.StringWidth(ch.Label(it)) + 3
	}
	if ch.Removable {
		w += xWidth
	}
	return w
}

func (ch *Chips[T]) remove(c *kit.Ctx) tea.Cmd {
	ch.RemoveAt(ch.Cursor)
	if ch.OnChange != nil {
		return ch.OnChange(c)
	}
	return nil
}

func (ch *Chips[T]) edit(c *kit.Ctx) tea.Cmd {
	if ch.Edit == nil || ch.Cursor < 0 || ch.Cursor >= len(ch.Items) {
		return nil
	}
	return ch.Edit(c, ch.Cursor)
}

func (ch *Chips[T]) Bindings(c *kit.Ctx) []kit.Binding {
	if len(ch.Items) == 0 {
		return nil
	}
	bs := []kit.Binding{
		{Key: keys.LeftArrow(), Do: func(*kit.Ctx) tea.Cmd { ch.Move(-1); return nil }},
		{Key: keys.RightArrow(), Do: func(*kit.Ctx) tea.Cmd { ch.Move(1); return nil }},
	}
	if ch.Removable {
		bs = append(bs, kit.Binding{Key: keys.Remove(), Do: ch.remove})
	}
	if ch.Edit != nil {
		bs = append(bs, kit.Binding{Key: keys.EnterEdit(), Do: ch.edit})
	}
	return bs
}

func (ch *Chips[T]) Render(c *kit.Ctx, w, h int) string {
	return ch.View(c, w, c.Focused(), "")
}

func (ch *Chips[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if ev.Kind != kit.MouseClick || ev.Button != tea.MouseLeft {
		return false, nil
	}
	i, onX, _ := ch.Hit(ev.X, ev.Y)
	switch {
	case i < 0:
		return false, nil
	case onX:
		ch.Cursor = i
		return true, ch.remove(c)
	case ch.Lit(i) && ch.Edit != nil:
		return true, ch.edit(c)
	}
	ch.Cursor = i
	return true, nil
}
