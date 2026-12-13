// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package choice is a popup asking a question with a row of answers.
package choice

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// Choice is one answer. Do (may be nil) runs after the popup closed. Mark
// only a harmless answer as ClickOutside, never one that discards or deletes.
type Choice struct {
	Label        fmt.Stringer
	Keys         []key.Binding
	ClickOutside bool
	Do           func() tea.Cmd
}

type Popup struct {
	Question fmt.Stringer
	buttons  *widget.Buttons
}

// [Popup] implements [kit.Component]
var _ kit.Component = (*Popup)(nil)

// [Popup] implements [kit.Container]
var _ kit.Container = (*Popup)(nil)

// Open asks question; focus starts on the first choice.
func Open(c *kit.Ctx, question fmt.Stringer, choices ...Choice) kit.LayerID {
	return c.Open(New(question, choices...))
}

func New(question fmt.Stringer, choices ...Choice) *Popup {
	items := make([]widget.Button, len(choices))
	for i, ch := range choices {
		items[i] = widget.Button{Label: ch.Label, Keys: ch.Keys, ClickOutside: ch.ClickOutside, Press: ch.press}
	}
	return &Popup{question, widget.NewButtons(items...)}
}

func (ch Choice) press(c *kit.Ctx) tea.Cmd {
	c.Close()
	if ch.Do == nil {
		return nil
	}
	return ch.Do()
}

func (p *Popup) Children() []kit.Component   { return []kit.Component{p.buttons} }
func (p *Popup) FocusedChild() kit.Component { return p.buttons }

func (p *Popup) Render(c *kit.Ctx, w, h int) string {
	text := p.Question.String()
	text = lipgloss.NewStyle().MaxWidth(w).Width(min(w, max(lipgloss.Width(text), 24))).Render(text)
	width := lipgloss.Width(text)
	top := lipgloss.JoinVertical(lipgloss.Left, c.Theme().Text.Render(text), "")
	return lipgloss.JoinVertical(lipgloss.Left, top, c.RenderAt(p.buttons, 0, lipgloss.Height(top), width, 1))
}
