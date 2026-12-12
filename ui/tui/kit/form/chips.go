// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

// Chips holds a list of values shown as chips, with a [+] at the end that
// opens a popup to add one. Its value is a []T without duplicates; for
// records, hold their ids and look the label up in Format.
type Chips[T comparable] struct {
	Label       fmt.Stringer
	Placeholder fmt.Stringer
	kit.Disableable
	// AddLabel, when set, turns [+] into [ + AddLabel ].
	AddLabel fmt.Stringer
	// Add opens a popup and calls add with the picked value; nil hides [+].
	Add func(c *kit.Ctx, current []T, add func(T) tea.Cmd) tea.Cmd
	// Edit, when set, opens chip v on enter and calls set with the new value;
	// without it enter removes the chip.
	Edit   func(c *kit.Ctx, v T, set func(T) tea.Cmd) tea.Cmd
	chips  widget.Chips[T]
	onPlus bool
}

// [Chips] implements [Element]
var _ Element = (*Chips[int])(nil)

// [Chips] implements [Sizer]
var _ Sizer = (*Chips[int])(nil)

// [Chips] implements [kit.Keyed]
var _ kit.Keyed = (*Chips[int])(nil)

// [Chips] implements [kit.Disabler]
var _ kit.Disabler = (*Chips[int])(nil)

// [Chips] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Chips[int])(nil)

func NewChips[T comparable](label fmt.Stringer, format func(T) string, add func(c *kit.Ctx, current []T, add func(T) tea.Cmd) tea.Cmd) *Chips[T] {
	e := &Chips[T]{Label: label, Add: add, onPlus: true}
	e.chips.Label = format
	e.chips.Removable = true
	return e
}

func (e *Chips[T]) Value() any {
	if len(e.chips.Items) == 0 {
		return []T(nil)
	}
	return slices.Clone(e.chips.Items)
}

func (e *Chips[T]) SetValue(v any) {
	if items, ok := v.([]T); ok {
		e.chips.Items = unique(items)
		e.chips.Clamp()
	}
}

func (e *Chips[T]) Reset()          { e.chips.Items, e.chips.Cursor, e.onPlus = nil, 0, true }
func (e *Chips[T]) Focusable() bool { return !e.Disabled && (e.Add != nil || len(e.chips.Items) > 0) }

// Items returns the current values.
func (e *Chips[T]) Items() []T { return e.chips.Items }

// EditItem runs Edit for the chip holding v, e.g. instead of adding v twice.
func (e *Chips[T]) EditItem(c *kit.Ctx, v T) tea.Cmd {
	return e.edit(c, slices.Index(e.chips.Items, v))
}

func (e *Chips[T]) plusText() string {
	if label := str(e.AddLabel); label != "" {
		return "[ + " + label + " ]"
	}
	return "[+]"
}

// MinWidth is the width of [+], the least the element needs on a line.
func (e *Chips[T]) MinWidth() int { return ansi.StringWidth(e.plusText()) }

func (e *Chips[T]) NaturalWidth() int {
	w := e.chips.NaturalWidth()
	switch {
	case e.Add != nil && w > 0:
		w += 1 + e.MinWidth()
	case e.Add != nil:
		w = e.MinWidth()
	case w == 0:
		w = ansi.StringWidth(str(e.Placeholder))
	}
	return max(ansi.StringWidth(str(e.Label)), w)
}

// plus reports whether [+] has the focus within the element.
func (e *Chips[T]) plus() bool {
	return e.Add != nil && (e.onPlus || len(e.chips.Items) == 0)
}

func (e *Chips[T]) add(c *kit.Ctx) tea.Cmd {
	if e.Disabled || e.Add == nil {
		return nil
	}
	return e.Add(c, slices.Clone(e.chips.Items), func(v T) tea.Cmd {
		if slices.Contains(e.chips.Items, v) {
			return nil
		}
		e.chips.Items = append(e.chips.Items, v)
		return Changed(c)
	})
}

func (e *Chips[T]) edit(c *kit.Ctx, i int) tea.Cmd {
	if e.Disabled || e.Edit == nil || i < 0 || i >= len(e.chips.Items) {
		return nil
	}
	old := e.chips.Items[i]
	return e.Edit(c, old, func(v T) tea.Cmd {
		i := slices.Index(e.chips.Items, old)
		if i < 0 || v == old {
			return nil
		}
		if slices.Contains(e.chips.Items, v) {
			e.chips.RemoveAt(i)
		} else {
			e.chips.Items[i] = v
		}
		return Changed(c)
	})
}

func (e *Chips[T]) remove(c *kit.Ctx, i int) tea.Cmd {
	e.chips.RemoveAt(i)
	if len(e.chips.Items) == 0 {
		e.onPlus = true
	}
	return Changed(c)
}

func (e *Chips[T]) Bindings(c *kit.Ctx) []kit.Binding {
	n := len(e.chips.Items)
	left := func(c *kit.Ctx) tea.Cmd {
		switch {
		case e.plus() && n > 0:
			e.onPlus = false
			e.chips.Cursor = n - 1
		case !e.plus() && e.chips.Move(-1):
		default:
			return Act(c, Prev)
		}
		return nil
	}
	right := func(c *kit.Ctx) tea.Cmd {
		switch {
		case !e.plus() && e.chips.Move(1):
		case !e.plus() && e.Add != nil:
			e.onPlus = true
		default:
			return Act(c, Next)
		}
		return nil
	}
	bs := []kit.Binding{
		{Key: keys.LeftArrow(), Do: left, Hidden: true},
		{Key: keys.RightArrow(), Do: right, Hidden: true},
		nav(keys.UpArrow(), Prev, true),
		nav(keys.DownArrow(), Next, true),
	}
	switch {
	case e.plus():
		bs = append(bs, kit.Binding{Key: keys.Open(), Do: e.add})
	case n > 0:
		bs = append(bs, kit.Binding{Key: keys.Remove(), Do: func(c *kit.Ctx) tea.Cmd { return e.remove(c, e.chips.Cursor) }})
		if e.Edit != nil {
			bs = append(bs, kit.Binding{Key: keys.EnterEdit(), Do: func(c *kit.Ctx) tea.Cmd { return e.edit(c, e.chips.Cursor) }})
		} else {
			bs = append(bs, kit.Binding{Key: keys.EnterRemove(), Do: func(c *kit.Ctx) tea.Cmd { return e.remove(c, e.chips.Cursor) }})
		}
	}
	return bs
}

func (e *Chips[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	y := ev.Y
	if str(e.Label) != "" {
		y--
	}
	i, onX, tail := e.chips.Hit(ev.X, y)
	switch {
	case tail:
		e.onPlus = true
		return true, e.add(c)
	case i < 0:
		return false, nil
	case onX:
		return true, e.remove(c, i)
	case e.chips.Lit(i) && e.Edit != nil:
		return true, e.edit(c, i)
	}
	e.onPlus = false
	e.chips.Cursor = i
	return true, nil
}

func (e *Chips[T]) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	focused := c.Focused()
	tail := ""
	if e.Add != nil {
		style := st.Button
		if focused && e.plus() {
			style = st.ButtonFocused
		}
		tail = style.Render(e.plusText())
	} else if len(e.chips.Items) == 0 {
		tail = st.Muted.Render(ansi.Truncate(str(e.Placeholder), w, "…"))
	}
	view := e.chips.View(c, w, focused && !e.plus(), tail)
	if label := labelView(c, str(e.Label), w); label != "" {
		return lipgloss.JoinVertical(lipgloss.Left, label, view)
	}
	return view
}

func unique[T comparable](items []T) []T {
	var out []T
	for _, v := range items {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
