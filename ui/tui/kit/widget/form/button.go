// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// Button runs press on enter or click; keys press it from anywhere in the
// form. A button has no value and needs no id.
type Button struct {
	kit.Disableable
	label fmt.Stringer
	keys  []key.Binding
	press func(c *kit.Ctx) tea.Cmd
}

// [Button] implements [Element]
var _ Element = (*Button)(nil)

// [Button] implements [Sizer]
var _ Sizer = (*Button)(nil)

// [Button] implements [Global]
var _ Global = (*Button)(nil)

// [Button] implements [kit.Keyed]
var _ kit.Keyed = (*Button)(nil)

// [Button] implements [kit.Disabler]
var _ kit.Disabler = (*Button)(nil)

// [Button] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Button)(nil)

func NewButton(label fmt.Stringer, press func(c *kit.Ctx) tea.Cmd, keys ...key.Binding) *Button {
	return &Button{kit.Disableable{}, label, keys, press}
}

// Disable disables or enables the button, like setting Disabled.
func (b *Button) Disable(on bool) *Button { b.Disabled = on; return b }

func (b *Button) Elements() []Element { return []Element{b} }

func (b *Button) Value() any      { return nil }
func (b *Button) SetValue(any)    {}
func (b *Button) Reset()          {}
func (b *Button) Focusable() bool { return !b.Disabled }

func (b *Button) NaturalWidth() int { return ansi.StringWidth(str(b.label)) + 4 }

func (b *Button) run(c *kit.Ctx) tea.Cmd {
	if b.Disabled || b.press == nil {
		return nil
	}
	return b.press(c)
}

func (b *Button) Bindings(c *kit.Ctx) []kit.Binding {
	click := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", strings.ToLower(str(b.label))))
	return append([]kit.Binding{{Key: click, Do: b.run}}, leftRight(true, true)...)
}

func (b *Button) GlobalBindings() []kit.Binding {
	if b.Disabled {
		return nil
	}
	bs := make([]kit.Binding, len(b.keys))
	for i, k := range b.keys {
		bs[i] = kit.Binding{Key: k, Do: b.run}
	}
	return bs
}

func (b *Button) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	return true, b.run(c)
}

func (b *Button) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	style := st.Button
	switch {
	case c.Disabled():
		style = st.ButtonDisabled
	case c.Focused():
		style = st.ButtonFocused
	}
	label := ansi.Truncate(str(b.label), max(0, w-4), "…")
	return lipgloss.PlaceHorizontal(w, lipgloss.Center, style.Render("[ "+label+" ]"))
}
