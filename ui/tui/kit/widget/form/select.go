// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
)

// Select picks one of its options in a popup, showing the selected one as
// [ a ]. enter or a click opens the popup. format renders an option; nil
// uses fmt.Sprint.
type Select[T comparable] struct {
	Base[Select[T], T]
	oneOf[T]
	placeholder fmt.Stringer
}

// [Select] implements [Element]
var _ Element = (*Select[int])(nil)

// [Select] implements [Sizer]
var _ Sizer = (*Select[int])(nil)

// [Select] implements [Emptier]
var _ Emptier = (*Select[int])(nil)

// [Select] implements [kit.Keyed]
var _ kit.Keyed = (*Select[int])(nil)

// [Select] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Select[int])(nil)

// [Select] implements [kit.Disabler]
var _ kit.Disabler = (*Select[int])(nil)

func NewSelect[T comparable](id string, label fmt.Stringer, options []T, format func(T) string) *Select[T] {
	s := &Select[T]{oneOf: newOneOf(options, format)}
	s.Init(s, id, label)
	return s
}

// Placeholder is shown while nothing is selected.
func (s *Select[T]) Placeholder(p fmt.Stringer) *Select[T] { s.placeholder = p; return s }

func (s *Select[T]) Value() any        { return s.selected() }
func (s *Select[T]) SetValue(v any)    { s.selectValue(v) }
func (s *Select[T]) Reset()            { s.sel = -1 }
func (s *Select[T]) Focusable() bool   { return !s.Disabled && len(s.options) > 0 }
func (s *Select[T]) Empty() bool       { return s.empty() }
func (s *Select[T]) NaturalWidth() int { return max(s.LabelWidth(), s.widest(s.placeholder)+4) }

// open shows the options in a popup, the cursor on the selected one.
func (s *Select[T]) open(c *kit.Ctx) tea.Cmd {
	if s.Disabled || len(s.options) == 0 {
		return nil
	}
	label := func(o T) string { return optionText(s.format, o) }
	choose.New(i18n.RawText(str(s.label)), s.options, label).Current(max(s.sel, 0)).Open(c, func(v T) tea.Cmd {
		i := slices.Index(s.options, v)
		if i == s.sel {
			return nil
		}
		s.sel = i
		return Changed(c)
	})
	return nil
}

func (s *Select[T]) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{
		{Key: keys.Open(), Do: s.open},
		nav(keys.UpArrow(), Prev, true),
		nav(keys.DownArrow(), Next, true),
	}
}

func (s *Select[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) || ev.Y != s.Top() {
		return false, nil
	}
	return true, s.open(c)
}

func (s *Select[T]) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	brackets, text := st.Muted, st.Muted
	if c.Focused() {
		brackets, text = st.SelectedParent, st.Text.Bold(true)
	}
	if s.Empty() {
		text = st.Muted
	}
	value := ansi.Truncate(s.text(s.placeholder), max(0, w-4), "…")
	return s.Frame(c, w, brackets.Render("[ ")+text.Render(value)+brackets.Render(" ]"))
}
