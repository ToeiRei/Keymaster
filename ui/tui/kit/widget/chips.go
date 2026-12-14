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
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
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
	// Style, when set, styles each chip that is neither highlighted nor
	// disabled, e.g. with [theme.Styles.ColorChip].
	Style func(st *theme.Styles, it T) lipgloss.Style
	kit.Disableable
	zones []chipZone
	tail  chipZone
}

// [Chips] implements [kit.Component]
var _ kit.Component = (*Chips[any])(nil)

// [Chips] implements [kit.Keyed]
var _ kit.Keyed = (*Chips[any])(nil)

// [Chips] implements [kit.Disabler]
var _ kit.Disabler = (*Chips[any])(nil)

// [Chips] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Chips[any])(nil)

const (
	// chipPad is the space on each side of a chip's label, together.
	chipPad = 2
	// xWidth is the room " ×" takes in a highlighted chip.
	xWidth = 2
)

// chipZone is a hit area on line y from x0 to x1; close is the × column or -1.
type chipZone struct {
	y, x0, x1, close int
	lit              bool
}

func (z chipZone) contains(x, y int) bool { return y == z.y && x >= z.x0 && x < z.x1 }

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
		if z.contains(x, y) {
			return i, z.close >= 0 && x >= z.close, false
		}
	}
	return -1, false, ch.tail.contains(x, y)
}

// Lit reports whether chip i was highlighted in the last view.
func (ch *Chips[T]) Lit(i int) bool { return i >= 0 && i < len(ch.zones) && ch.zones[i].lit }

// View lays the chips out in width w, highlighting the cursor chip if
// highlight is set. tail (one line, e.g. an input or a button) follows the
// last chip.
func (ch *Chips[T]) View(c *kit.Ctx, w int, highlight bool, tail string) string {
	w = max(w, 1)
	reserve := 0
	if ch.Removable && len(ch.Items) > 0 {
		reserve = xWidth
	}
	f := &flow{width: w - reserve}
	ch.zones = ch.zones[:0]
	for i, it := range ch.Items {
		lit := highlight && i == ch.Cursor
		ch.zones = append(ch.zones, ch.placeChip(c, f, it, lit, max(1, w-chipPad-reserve)))
	}
	ch.tail = chipZone{-1, 0, 0, -1, false}
	if tail != "" {
		x0 := f.place(tail, 0)
		ch.tail = chipZone{f.y, x0, x0 + lipgloss.Width(tail), -1, false}
	}
	return f.String()
}

// placeChip renders one chip into f, with " ×" before the right pad when it is
// lit and removable, and returns its zone.
func (ch *Chips[T]) placeChip(c *kit.Ctx, f *flow, it T, lit bool, maxLabel int) chipZone {
	suffix := ""
	if lit && ch.Removable {
		suffix = " ×"
	}
	text := " " + ansi.Truncate(ch.Label(it), maxLabel, "…") + suffix + " "
	style := c.Theme().Chip
	if ch.Style != nil {
		style = ch.Style(c.Theme(), it)
	}
	switch {
	case c.Disabled():
		style = c.Theme().ButtonDisabled
	case lit:
		style = c.Theme().ChipFocused
	}
	x0 := f.place(style.Render(text), ansi.StringWidth(suffix))
	z := chipZone{f.y, x0, x0 + ansi.StringWidth(text), -1, lit}
	if suffix != "" {
		z.close = z.x1 - 2 // the × sits before the right pad
	}
	return z
}

// NaturalWidth is the width of all chips on one line, with room for the ×.
func (ch *Chips[T]) NaturalWidth() int {
	if len(ch.Items) == 0 {
		return 0
	}
	w := 0
	for i, it := range ch.Items {
		if i > 0 {
			w++
		}
		w += ansi.StringWidth(ch.Label(it)) + chipPad
	}
	if ch.Removable {
		w += xWidth
	}
	return w
}

// flow places items left to right, one space apart, and wraps onto further
// lines. Lines break on the stable width, which leaves out the ×, against
// width, which has room for the × reserved; so highlighting a chip never moves
// it or anything after it to another line.
type flow struct {
	width     int
	lines     []string
	line      strings.Builder
	x, stable int
	y         int
}

// place appends s, whose last extra cells are the ×, and returns its column.
func (f *flow) place(s string, extra int) int {
	sw := lipgloss.Width(s)
	if f.stable > 0 && f.stable+1+sw-extra > f.width {
		f.newline()
	}
	if f.x > 0 {
		f.line.WriteString(" ")
		f.x++
		f.stable++
	}
	x0 := f.x
	f.line.WriteString(s)
	f.x += sw
	f.stable += sw - extra
	return x0
}

func (f *flow) newline() {
	f.lines = append(f.lines, f.line.String())
	f.line.Reset()
	f.x, f.stable = 0, 0
	f.y++
}

func (f *flow) String() string {
	lines := f.lines
	if f.line.Len() > 0 || len(lines) == 0 {
		lines = append(lines, f.line.String())
	}
	return strings.Join(lines, "\n")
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
		{Key: keys.LeftArrow(), Do: act(func() { ch.Move(-1) })},
		{Key: keys.RightArrow(), Do: act(func() { ch.Move(1) })},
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
