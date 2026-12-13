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
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
)

// oneOf is what Radio, Choice and Select share: one of the options, or none.
type oneOf[T comparable] struct {
	options []T
	format  func(T) string
	sel     int
}

func newOneOf[T comparable](options []T, format func(T) string) oneOf[T] {
	return oneOf[T]{options, format, -1}
}

func (o *oneOf[T]) empty() bool { return o.sel < 0 || o.sel >= len(o.options) }

func (o *oneOf[T]) selected() T {
	if o.empty() {
		var zero T
		return zero
	}
	return o.options[o.sel]
}

func (o *oneOf[T]) selectValue(v any) {
	if t, ok := v.(T); ok {
		o.sel = slices.Index(o.options, t)
	}
}

// Radio picks one of its options, all of them in view: (•) a  ( ) b. The
// arrows along the list select; at its ends they leave the element. format
// renders an option; nil uses fmt.Sprint.
type Radio[T comparable] struct {
	Base[Radio[T], T]
	oneOf[T]
	optionList
}

// [Radio] implements [Element]
var _ Element = (*Radio[int])(nil)

// [Radio] implements [Sizer]
var _ Sizer = (*Radio[int])(nil)

// [Radio] implements [Emptier]
var _ Emptier = (*Radio[int])(nil)

// [Radio] implements [kit.Keyed]
var _ kit.Keyed = (*Radio[int])(nil)

// [Radio] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Radio[int])(nil)

// [Radio] implements [kit.Disabler]
var _ kit.Disabler = (*Radio[int])(nil)

func NewRadio[T comparable](id string, label fmt.Stringer, options []T, format func(T) string) *Radio[T] {
	r := &Radio[T]{oneOf: newOneOf(options, format)}
	r.Init(r, id, label)
	return r
}

// Vertical puts one option per line.
func (r *Radio[T]) Vertical() *Radio[T] { r.vertical = true; return r }

func (r *Radio[T]) Value() any      { return r.selected() }
func (r *Radio[T]) SetValue(v any)  { r.selectValue(v) }
func (r *Radio[T]) Reset()          { r.sel = -1 }
func (r *Radio[T]) Focusable() bool { return !r.Disabled && len(r.options) > 0 }
func (r *Radio[T]) Empty() bool     { return r.empty() }

func (r *Radio[T]) texts() []string {
	texts := make([]string, len(r.options))
	for i, o := range r.options {
		mark := "( ) "
		if i == r.sel {
			mark = "(•) "
		}
		texts[i] = mark + optionText(r.format, o)
	}
	return texts
}

func (r *Radio[T]) NaturalWidth() int { return max(r.LabelWidth(), r.width(r.texts())) }

func (r *Radio[T]) move(d int) bool {
	next := r.sel + d
	if r.sel < 0 {
		next = 0
	}
	if next < 0 || next >= len(r.options) {
		return false
	}
	r.sel = next
	return true
}

func (r *Radio[T]) Bindings(c *kit.Ctx) []kit.Binding { return r.bindings(r.move, true) }

func (r *Radio[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	switch i := r.hit(ev.X, ev.Y-r.Top()); i {
	case -1:
		return false, nil
	case r.sel:
		return true, nil
	default:
		r.sel = i
		return true, Changed(c)
	}
}

func (r *Radio[T]) Render(c *kit.Ctx, w, h int) string {
	body := r.render(w, r.texts(), func(i int) lipgloss.Style { return optionStyle(c, i == r.sel) })
	return r.Frame(c, w, body)
}

// text is the selected option, or placeholder while there is none.
func (o *oneOf[T]) text(placeholder fmt.Stringer) string {
	if o.empty() {
		return str(placeholder)
	}
	return optionText(o.format, o.options[o.sel])
}

// widest is the width of the widest option or placeholder.
func (o *oneOf[T]) widest(placeholder fmt.Stringer) int {
	w := ansi.StringWidth(str(placeholder))
	for _, opt := range o.options {
		w = max(w, ansi.StringWidth(optionText(o.format, opt)))
	}
	return w
}

// Choice picks one of its options, showing only the selected one: ◂ a ▸.
// ←/→ cycle through the options. format renders an option; nil uses
// fmt.Sprint.
type Choice[T comparable] struct {
	Base[Choice[T], T]
	oneOf[T]
	placeholder fmt.Stringer
}

// [Choice] implements [Element]
var _ Element = (*Choice[int])(nil)

// [Choice] implements [Sizer]
var _ Sizer = (*Choice[int])(nil)

// [Choice] implements [Emptier]
var _ Emptier = (*Choice[int])(nil)

// [Choice] implements [kit.Keyed]
var _ kit.Keyed = (*Choice[int])(nil)

// [Choice] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Choice[int])(nil)

// [Choice] implements [kit.Disabler]
var _ kit.Disabler = (*Choice[int])(nil)

func NewChoice[T comparable](id string, label fmt.Stringer, options []T, format func(T) string) *Choice[T] {
	s := &Choice[T]{oneOf: newOneOf(options, format)}
	s.Init(s, id, label)
	return s
}

// Placeholder is shown while nothing is selected.
func (s *Choice[T]) Placeholder(p fmt.Stringer) *Choice[T] { s.placeholder = p; return s }

func (s *Choice[T]) Value() any        { return s.selected() }
func (s *Choice[T]) SetValue(v any)    { s.selectValue(v) }
func (s *Choice[T]) Reset()            { s.sel = -1 }
func (s *Choice[T]) Focusable() bool   { return !s.Disabled && len(s.options) > 0 }
func (s *Choice[T]) Empty() bool       { return s.empty() }
func (s *Choice[T]) NaturalWidth() int { return max(s.LabelWidth(), s.widest(s.placeholder)+4) }

func (s *Choice[T]) cycle(c *kit.Ctx, d int) tea.Cmd {
	n := len(s.options)
	switch {
	case n == 0:
		return nil
	case s.Empty() && d > 0:
		s.sel = 0
	case s.Empty():
		s.sel = n - 1
	default:
		s.sel = ((s.sel+d)%n + n) % n
	}
	return Changed(c)
}

func (s *Choice[T]) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{
		{Key: keys.Left(), Do: func(c *kit.Ctx) tea.Cmd { return s.cycle(c, -1) }},
		{Key: keys.Right(), Do: func(c *kit.Ctx) tea.Cmd { return s.cycle(c, 1) }},
		nav(keys.UpArrow(), Prev, true),
		nav(keys.DownArrow(), Next, true),
		nav(keys.NextEnter(), Next, true),
	}
}

func (s *Choice[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) || ev.Y != s.Top() {
		return false, nil
	}
	if ev.X < 2 {
		return true, s.cycle(c, -1)
	}
	return true, s.cycle(c, 1)
}

func (s *Choice[T]) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	arrows, text := st.Muted, st.Muted
	if c.Focused() {
		arrows, text = st.SelectedParent, st.Text.Bold(true)
	}
	if s.Empty() {
		text = st.Muted
	}
	value := ansi.Truncate(s.text(s.placeholder), max(0, w-4), "…")
	body := arrows.Render("◂ ") + text.Render(value) + arrows.Render(" ▸")
	return s.Frame(c, w, body)
}
