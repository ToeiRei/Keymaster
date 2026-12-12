// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// CheckGroup checks any of its options: [x] a  [ ] b. Its value is a []T
// in the order of the options, nil when none is checked. format renders an
// option; nil uses fmt.Sprint.
type CheckGroup[T comparable] struct {
	Base[CheckGroup[T], []T]
	options []T
	format  func(T) string
	optionList
	checked map[T]bool
	cursor  int
}

// [CheckGroup] implements [Element]
var _ Element = (*CheckGroup[int])(nil)

// [CheckGroup] implements [Sizer]
var _ Sizer = (*CheckGroup[int])(nil)

// [CheckGroup] implements [kit.Keyed]
var _ kit.Keyed = (*CheckGroup[int])(nil)

// [CheckGroup] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*CheckGroup[int])(nil)

// [CheckGroup] implements [kit.Disabler]
var _ kit.Disabler = (*CheckGroup[int])(nil)

func NewCheckGroup[T comparable](id string, label fmt.Stringer, options []T, format func(T) string) *CheckGroup[T] {
	g := &CheckGroup[T]{options: options, format: format, checked: map[T]bool{}}
	g.Init(g, id, label)
	return g
}

// Vertical puts one option per line.
func (g *CheckGroup[T]) Vertical() *CheckGroup[T] { g.vertical = true; return g }

func (g *CheckGroup[T]) Value() any {
	var out []T
	for _, o := range g.options {
		if g.checked[o] {
			out = append(out, o)
		}
	}
	return out
}

func (g *CheckGroup[T]) SetValue(v any) {
	items, ok := v.([]T)
	if !ok {
		return
	}
	clear(g.checked)
	for _, it := range items {
		if slices.Contains(g.options, it) {
			g.checked[it] = true
		}
	}
}

func (g *CheckGroup[T]) Reset()          { clear(g.checked); g.cursor = 0 }
func (g *CheckGroup[T]) Focusable() bool { return !g.Disabled && len(g.options) > 0 }

func (g *CheckGroup[T]) texts() []string {
	texts := make([]string, len(g.options))
	for i, o := range g.options {
		texts[i] = widget.CheckOf(g.checked[o]).Box() + " " + optionText(g.format, o)
	}
	return texts
}

func (g *CheckGroup[T]) NaturalWidth() int { return max(g.LabelWidth(), g.width(g.texts())) }

func (g *CheckGroup[T]) move(d int) bool {
	next := g.cursor + d
	if next < 0 || next >= len(g.options) {
		return false
	}
	g.cursor = next
	return true
}

func (g *CheckGroup[T]) toggle(c *kit.Ctx, i int) tea.Cmd {
	if i < 0 || i >= len(g.options) {
		return nil
	}
	g.cursor = i
	o := g.options[i]
	g.checked[o] = !g.checked[o]
	return Changed(c)
}

func (g *CheckGroup[T]) Bindings(c *kit.Ctx) []kit.Binding {
	toggle := func(c *kit.Ctx) tea.Cmd { return g.toggle(c, g.cursor) }
	return append([]kit.Binding{{Key: keys.ToggleEnter(), Do: toggle}}, g.bindings(g.move, false)...)
}

func (g *CheckGroup[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	i := g.hit(ev.X, ev.Y-g.Top())
	if i < 0 {
		return false, nil
	}
	return true, g.toggle(c, i)
}

func (g *CheckGroup[T]) Render(c *kit.Ctx, w, h int) string {
	body := g.render(w, g.texts(), func(i int) lipgloss.Style { return optionStyle(c, i == g.cursor) })
	return g.Frame(c, w, body)
}
