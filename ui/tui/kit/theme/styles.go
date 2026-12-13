// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package theme

import "charm.land/lipgloss/v2"

// Styles are the ready-to-use styles derived from a palette.
type Styles struct {
	Palette Palette

	Text           lipgloss.Style
	Muted          lipgloss.Style
	Bold           lipgloss.Style
	Title          lipgloss.Style
	SectionTitle   lipgloss.Style
	Value          lipgloss.Style
	Success        lipgloss.Style
	Warning        lipgloss.Style
	Error          lipgloss.Style
	Info           lipgloss.Style
	Selected       lipgloss.Style
	SelectedParent lipgloss.Style
	Button         lipgloss.Style
	ButtonFocused  lipgloss.Style
	ButtonDisabled lipgloss.Style
	Chip           lipgloss.Style
	ChipFocused    lipgloss.Style
	Frame          lipgloss.Style
	Rule           lipgloss.Style
	Dim            lipgloss.Style
	HelpKey        lipgloss.Style
	HelpDesc       lipgloss.Style
	HelpSep        lipgloss.Style
}

func NewStyles(p Palette) *Styles {
	s := lipgloss.NewStyle()
	return &Styles{
		Palette:        p,
		Text:           s.Foreground(p.Text),
		Muted:          s.Foreground(p.Muted),
		Bold:           s.Bold(true),
		Title:          s.Bold(true),
		SectionTitle:   s.Foreground(p.Info).Bold(true),
		Value:          s.Foreground(p.Success).Bold(true),
		Success:        s.Foreground(p.Success).Bold(true),
		Warning:        s.Foreground(p.Warning).Bold(true),
		Error:          s.Foreground(p.Error).Bold(true),
		Info:           s.Foreground(p.Info).Bold(true),
		Selected:       s.Foreground(p.AccentText).Background(p.Accent),
		SelectedParent: s.Foreground(p.Accent),
		Button:         s.Foreground(p.Text),
		ButtonFocused:  s.Foreground(p.AccentText).Background(p.Accent).Bold(true),
		ButtonDisabled: s.Foreground(p.Muted).Faint(true),
		Chip:           s.Foreground(p.Text).Background(p.Border),
		ChipFocused:    s.Foreground(p.AccentText).Background(p.Accent),
		Frame:          s.Border(lipgloss.NormalBorder()).BorderForeground(p.Border).Padding(0, 1),
		Rule:           s.BorderStyle(lipgloss.NormalBorder()).BorderForeground(p.Border),
		Dim:            s.Foreground(p.Dim),
		HelpKey:        s.Foreground(p.HelpKey),
		HelpDesc:       s.Foreground(p.HelpDesc),
		HelpSep:        s.Foreground(p.HelpSep),
	}
}
