// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package message is a popup showing a message with an Ok button.
package message

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

type Severity int

const (
	Success Severity = iota
	Info
	Warning
	Error
)

var titles = map[Severity]string{
	Success: "popup.severity_success",
	Info:    "popup.severity_info",
	Warning: "popup.severity_warning",
	Error:   "popup.severity_error",
}

type Popup struct {
	Severity Severity
	Text     fmt.Stringer
	buttons  *widget.Buttons
}

// [Popup] implements [kit.Component]
var _ kit.Component = (*Popup)(nil)

// [Popup] implements [kit.Container]
var _ kit.Container = (*Popup)(nil)

// [Popup] implements [kit.Titled]
var _ kit.Titled = (*Popup)(nil)

func New(severity Severity, text fmt.Stringer) *Popup {
	p := &Popup{Severity: severity, Text: text}
	p.buttons = widget.NewButtons(widget.Button{
		Label:        i18n.Text("popup.ok"),
		Keys:         []key.Binding{keys.Close()},
		ClickOutside: true,
		Press:        func(c *kit.Ctx) tea.Cmd { c.Close(); return nil },
	})
	return p
}

// Open shows a message; onClose (may be nil) runs once it is closed.
func Open(c *kit.Ctx, severity Severity, text fmt.Stringer, onClose func() tea.Cmd) kit.LayerID {
	var opts []kit.LayerOpt
	if onClose != nil {
		opts = append(opts, kit.OnClose(onClose))
	}
	return c.Open(New(severity, text), opts...)
}

func (p *Popup) Title() string { return i18n.T(titles[p.Severity]) }

func (p *Popup) Children() []kit.Component   { return []kit.Component{p.buttons} }
func (p *Popup) FocusedChild() kit.Component { return p.buttons }

func (p *Popup) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	title := map[Severity]lipgloss.Style{Success: st.Success, Info: st.Info, Warning: st.Warning, Error: st.Error}[p.Severity]
	text := lipgloss.NewStyle().MaxWidth(w).Width(min(w, max(lipgloss.Width(p.Text.String()), 20))).Render(p.Text.String())
	width := lipgloss.Width(text)
	top := lipgloss.JoinVertical(lipgloss.Center,
		lipgloss.PlaceHorizontal(width, lipgloss.Center, title.Render(p.Title())),
		"",
		text,
		"",
	)
	return lipgloss.JoinVertical(lipgloss.Left, top, c.RenderAt(p.buttons, 0, lipgloss.Height(top), width, 1))
}
