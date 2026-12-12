// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

// Checkbox toggles a bool with space, enter or a click.
type Checkbox struct {
	Base[Checkbox, bool]
	checked bool
}

// [Checkbox] implements [Element]
var _ Element = (*Checkbox)(nil)

// [Checkbox] implements [Sizer]
var _ Sizer = (*Checkbox)(nil)

// [Checkbox] implements [kit.Keyed]
var _ kit.Keyed = (*Checkbox)(nil)

// [Checkbox] implements [kit.Disabler]
var _ kit.Disabler = (*Checkbox)(nil)

// [Checkbox] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Checkbox)(nil)

func NewCheckbox(id string, label fmt.Stringer) *Checkbox {
	cb := &Checkbox{}
	cb.Init(cb, id, label)
	return cb
}

func (cb *Checkbox) Value() any { return cb.checked }

func (cb *Checkbox) SetValue(v any) {
	if b, ok := v.(bool); ok {
		cb.checked = b
	}
}

func (cb *Checkbox) Reset()          { cb.checked = false }
func (cb *Checkbox) Focusable() bool { return !cb.Disabled }

func (cb *Checkbox) NaturalWidth() int { return cb.LabelWidth() + 4 }

func (cb *Checkbox) toggle(c *kit.Ctx) tea.Cmd {
	cb.checked = !cb.checked
	return Changed(c)
}

func (cb *Checkbox) Bindings(c *kit.Ctx) []kit.Binding {
	return append([]kit.Binding{{Key: toggleKey(), Do: cb.toggle}}, leftRight(true, true)...)
}

// toggleKey toggles with space or enter.
func toggleKey() key.Binding {
	return key.NewBinding(key.WithKeys("space", "enter"), key.WithHelp("space", i18n.T("keys.toggle")))
}

func (cb *Checkbox) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if !leftClick(ev) {
		return false, nil
	}
	return true, cb.toggle(c)
}

func (cb *Checkbox) Render(c *kit.Ctx, w, h int) string {
	box := widget.CheckOf(cb.checked).Box()
	if label := cb.labelText(); label != "" {
		box += " " + label
	}
	return cb.below(c, w, optionStyle(c, true).Render(ansi.Truncate(box, w, "…")))
}
