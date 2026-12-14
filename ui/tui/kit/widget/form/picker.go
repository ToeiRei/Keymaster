// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// Picker holds a value chosen in a popup. open receives the current value
// and calls set with the new one, returning set's command; format shows it.
type Picker[T any] struct {
	Base[Picker[T], T]
	open   func(c *kit.Ctx, current T, set func(T) tea.Cmd) tea.Cmd
	format func(T) string
	style  func(st *theme.Styles, v T) string
	value  T
}

// [Picker] implements [Element]
var _ Element = (*Picker[int])(nil)

// [Picker] implements [Sizer]
var _ Sizer = (*Picker[int])(nil)

// [Picker] implements [kit.Keyed]
var _ kit.Keyed = (*Picker[int])(nil)

// [Picker] implements [kit.Disabler]
var _ kit.Disabler = (*Picker[int])(nil)

// [Picker] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Picker[int])(nil)

func NewPicker[T any](id string, label fmt.Stringer, open func(c *kit.Ctx, current T, set func(T) tea.Cmd) tea.Cmd, format func(T) string) *Picker[T] {
	p := &Picker[T]{open: open, format: format}
	p.Init(p, id, label)
	return p
}

// Style draws a picked value styled, e.g. as a colored chip, in place of
// format; format still gives its width.
func (p *Picker[T]) Style(fn func(st *theme.Styles, v T) string) *Picker[T] { p.style = fn; return p }

func (p *Picker[T]) Value() any { return p.value }
func (p *Picker[T]) SetValue(v any) {
	if t, ok := v.(T); ok {
		p.value = t
	}
}
func (p *Picker[T]) Reset()          { var zero T; p.value = zero }
func (p *Picker[T]) Focusable() bool { return !p.Disabled }

func (p *Picker[T]) NaturalWidth() int {
	return max(p.TextWidth(), ansi.StringWidth(p.text())+4)
}

// text is the formatted value; without format it uses fmt.Sprint.
func (p *Picker[T]) text() string { return optionText(p.format, p.value) }

func (p *Picker[T]) pick(c *kit.Ctx) tea.Cmd {
	if p.Disabled || p.open == nil {
		return nil
	}
	return p.open(c, p.value, func(v T) tea.Cmd {
		p.value = v
		return Changed(c)
	})
}

func (p *Picker[T]) Bindings(c *kit.Ctx) []kit.Binding {
	return append([]kit.Binding{{Key: keys.Open(), Do: p.pick}}, leftRight(true, true)...)
}

func (p *Picker[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	return true, p.pick(c)
}

func (p *Picker[T]) Render(c *kit.Ctx, w, h int) string {
	l := LookOf(c)
	value := l.ValueOr(empty(p)).Render(ansi.Truncate(p.text(), max(0, w-4), "…"))
	if p.style != nil && !empty(p) {
		value = ansi.Truncate(p.style(c.Theme(), p.value), max(0, w-4), "…")
	}
	return p.Frame(c, w, l.Decor.Render("[ ")+value+l.Decor.Render(" ]"))
}
