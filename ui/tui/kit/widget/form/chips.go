// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// Chips holds a list of values shown as chips, with a [+] at the end that
// opens a popup to add one. Its value is a []T without duplicates; for
// records, hold their ids and look the label up in format. add opens a
// popup and calls add with the picked value; nil hides [+].
type Chips[T comparable] struct {
	Base[Chips[T], []T]
	placeholder fmt.Stringer
	addLabel    fmt.Stringer
	addFn       func(c *kit.Ctx, current []T, add func(T) tea.Cmd) tea.Cmd
	editFn      func(c *kit.Ctx, v T, set func(T) tea.Cmd) tea.Cmd
	chips       widget.Chips[T]
	onPlus      bool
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

func NewChips[T comparable](id string, label fmt.Stringer, format func(T) string, add func(c *kit.Ctx, current []T, add func(T) tea.Cmd) tea.Cmd) *Chips[T] {
	e := &Chips[T]{addFn: add, chips: widget.Chips[T]{Label: format, Removable: true}, onPlus: true}
	e.Init(e, id, label)
	return e
}

// Placeholder is shown while there are no chips and no [+].
func (e *Chips[T]) Placeholder(s fmt.Stringer) *Chips[T] { e.placeholder = s; return e }

// AddLabel turns [+] into [ + label ].
func (e *Chips[T]) AddLabel(s fmt.Stringer) *Chips[T] { e.addLabel = s; return e }

// Edit opens chip v on enter and calls set with the new value; without it
// enter removes the chip.
func (e *Chips[T]) Edit(fn func(c *kit.Ctx, v T, set func(T) tea.Cmd) tea.Cmd) *Chips[T] {
	e.editFn = fn
	return e
}

func (e *Chips[T]) Value() any     { return chipsValue(&e.chips) }
func (e *Chips[T]) SetValue(v any) { setChips(&e.chips, v) }

func (e *Chips[T]) Reset()          { e.chips.Items, e.chips.Cursor, e.onPlus = nil, 0, true }
func (e *Chips[T]) Focusable() bool { return !e.Disabled && (e.addFn != nil || len(e.chips.Items) > 0) }

// Items returns the current values.
func (e *Chips[T]) Items() []T { return e.chips.Items }

// EditItem runs Edit for the chip holding v, e.g. instead of adding v twice.
func (e *Chips[T]) EditItem(c *kit.Ctx, v T) tea.Cmd {
	return e.editAt(c, slices.Index(e.chips.Items, v))
}

func (e *Chips[T]) plusText() string {
	if label := str(e.addLabel); label != "" {
		return "[ + " + label + " ]"
	}
	return "[+]"
}

// MinWidth is the width of [+], the least the element needs on a line.
func (e *Chips[T]) MinWidth() int { return ansi.StringWidth(e.plusText()) }

func (e *Chips[T]) NaturalWidth() int {
	w := e.chips.NaturalWidth()
	switch {
	case e.addFn != nil && w > 0:
		w += 1 + e.MinWidth()
	case e.addFn != nil:
		w = e.MinWidth()
	case w == 0:
		w = ansi.StringWidth(str(e.placeholder))
	}
	return max(e.TextWidth(), w)
}

// plus reports whether [+] has the focus within the element.
func (e *Chips[T]) plus() bool {
	return e.addFn != nil && (e.onPlus || len(e.chips.Items) == 0)
}

func (e *Chips[T]) add(c *kit.Ctx) tea.Cmd {
	if e.Disabled || e.addFn == nil {
		return nil
	}
	return e.addFn(c, slices.Clone(e.chips.Items), func(v T) tea.Cmd {
		if slices.Contains(e.chips.Items, v) {
			return nil
		}
		e.chips.Items = append(e.chips.Items, v)
		return Changed(c)
	})
}

func (e *Chips[T]) editAt(c *kit.Ctx, i int) tea.Cmd {
	if e.Disabled || e.editFn == nil || i < 0 || i >= len(e.chips.Items) {
		return nil
	}
	old := e.chips.Items[i]
	return e.editFn(c, old, func(v T) tea.Cmd {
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

func (e *Chips[T]) editCursor(c *kit.Ctx) tea.Cmd { return e.editAt(c, e.chips.Cursor) }

func (e *Chips[T]) remove(c *kit.Ctx, i int) tea.Cmd {
	e.chips.RemoveAt(i)
	if len(e.chips.Items) == 0 {
		e.onPlus = true
	}
	return Changed(c)
}

func (e *Chips[T]) removeCursor(c *kit.Ctx) tea.Cmd { return e.remove(c, e.chips.Cursor) }

// left moves from [+] to the last chip, along the chips, then out.
func (e *Chips[T]) left(c *kit.Ctx) tea.Cmd {
	n := len(e.chips.Items)
	switch {
	case e.plus() && n > 0:
		e.onPlus = false
		e.chips.Cursor = n - 1
	case e.plus() || !e.chips.Move(-1):
		return Act(c, Prev)
	}
	return nil
}

// right moves along the chips, to [+], then out.
func (e *Chips[T]) right(c *kit.Ctx) tea.Cmd {
	switch {
	case e.plus():
		return Act(c, Next)
	case e.chips.Move(1):
	case e.addFn != nil:
		e.onPlus = true
	default:
		return Act(c, Next)
	}
	return nil
}

func (e *Chips[T]) Bindings(c *kit.Ctx) []kit.Binding {
	bs := []kit.Binding{
		{Key: keys.LeftArrow(), Do: e.left, Hidden: true},
		{Key: keys.RightArrow(), Do: e.right, Hidden: true},
		nav(keys.UpArrow(), Prev, true),
		nav(keys.DownArrow(), Next, true),
	}
	switch {
	case e.plus():
		return append(bs, kit.Binding{Key: keys.Open(), Do: e.add})
	case len(e.chips.Items) == 0:
		return bs
	}
	enter := kit.Binding{Key: keys.EnterRemove(), Do: e.removeCursor}
	if e.editFn != nil {
		enter = kit.Binding{Key: keys.EnterEdit(), Do: e.editCursor}
	}
	return append(bs, kit.Binding{Key: keys.Remove(), Do: e.removeCursor}, enter)
}

func (e *Chips[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	i, onX, tail := e.chips.Hit(ev.X, ev.Y-e.Top())
	switch {
	case tail:
		e.onPlus = true
		return true, e.add(c)
	case i < 0:
		return false, nil
	case onX:
		return true, e.remove(c, i)
	case e.chips.Lit(i) && e.editFn != nil:
		return true, e.editAt(c, i)
	}
	e.onPlus = false
	e.chips.Cursor = i
	return true, nil
}

func (e *Chips[T]) Render(c *kit.Ctx, w, h int) string {
	return e.Frame(c, w, e.chips.View(c, w, c.Focused() && !e.plus(), e.tail(c, w)))
}

// tail follows the chips: [+], or the placeholder while there are none.
func (e *Chips[T]) tail(c *kit.Ctx, w int) string {
	st := c.Theme()
	switch {
	case e.addFn != nil && c.Disabled():
		return st.ButtonDisabled.Render(e.plusText())
	case e.addFn != nil && c.Focused() && e.plus():
		return st.ButtonFocused.Render(e.plusText())
	case e.addFn != nil:
		return st.Button.Render(e.plusText())
	case len(e.chips.Items) == 0:
		return LookOf(c).Placeholder.Render(ansi.Truncate(str(e.placeholder), w, "…"))
	}
	return ""
}

// chipsValue is a copy of the items of ch, nil when there are none.
func chipsValue[T any](ch *widget.Chips[T]) any {
	if len(ch.Items) == 0 {
		return []T(nil)
	}
	return slices.Clone(ch.Items)
}

// setChips sets the items of ch to v if it is a []T, without duplicates.
func setChips[T comparable](ch *widget.Chips[T], v any) {
	if items, ok := v.([]T); ok {
		ch.Items = unique(items)
		ch.Clamp()
	}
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
