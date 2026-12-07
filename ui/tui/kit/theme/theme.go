// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package theme holds the semantic colors and derived styles of the TUI.
// Components never hard-code colors; they use [Styles] from kit.Ctx.Theme.
package theme

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Palette is a set of semantic colors for one background brightness.
type Palette struct {
	Text       color.Color
	Muted      color.Color
	Accent     color.Color
	AccentText color.Color
	Success    color.Color
	Warning    color.Color
	Error      color.Color
	Info       color.Color
	Border     color.Color
	Dim        color.Color
	HelpKey    color.Color
	HelpDesc   color.Color
	HelpSep    color.Color
}

// Theme picks a palette by background brightness.
type Theme struct {
	Name  string
	Light Palette
	Dark  Palette
}

func (t Theme) Palette(dark bool) Palette {
	if dark {
		return t.Dark
	}
	return t.Light
}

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
		Button:         s.Foreground(p.Muted),
		ButtonFocused:  s.Foreground(p.AccentText).Background(p.Accent).Bold(true),
		Frame:          s.Border(lipgloss.NormalBorder()).BorderForeground(p.Border).Padding(0, 1),
		Rule:           s.BorderStyle(lipgloss.NormalBorder()).BorderForeground(p.Border),
		Dim:            s.Foreground(p.Dim),
		HelpKey:        s.Foreground(p.HelpKey),
		HelpDesc:       s.Foreground(p.HelpDesc),
		HelpSep:        s.Foreground(p.HelpSep),
	}
}

var c = lipgloss.Color

// Default carries over the colors the TUI used before themes existed.
var Default = Theme{
	Name: "default",
	Dark: Palette{
		Text: c("7"), Muted: c("8"), Accent: c("#8655B1"), AccentText: c("#000000"),
		Success: c("10"), Warning: c("3"), Error: c("1"), Info: c("6"),
		Border: c("8"), Dim: c("#3C3C3C"),
		HelpKey: c("#626262"), HelpDesc: c("#4A4A4A"), HelpSep: c("#3C3C3C"),
	},
	Light: Palette{
		Text: c("0"), Muted: c("8"), Accent: c("#8655B1"), AccentText: c("#FFFFFF"),
		Success: c("2"), Warning: c("3"), Error: c("1"), Info: c("6"),
		Border: c("8"), Dim: c("#DDDADA"),
		HelpKey: c("#909090"), HelpDesc: c("#B2B2B2"), HelpSep: c("#DADADA"),
	},
}

// Mono uses only the terminal's default colors plus grays.
var Mono = Theme{
	Name: "mono",
	Dark: Palette{
		Text: c("15"), Muted: c("245"), Accent: c("15"), AccentText: c("0"),
		Success: c("15"), Warning: c("15"), Error: c("15"), Info: c("15"),
		Border: c("240"), Dim: c("237"),
		HelpKey: c("250"), HelpDesc: c("243"), HelpSep: c("238"),
	},
	Light: Palette{
		Text: c("0"), Muted: c("242"), Accent: c("0"), AccentText: c("15"),
		Success: c("0"), Warning: c("0"), Error: c("0"), Info: c("0"),
		Border: c("248"), Dim: c("252"),
		HelpKey: c("238"), HelpDesc: c("244"), HelpSep: c("250"),
	},
}

// All lists the built-in themes in display order.
var All = []Theme{Default, Mono}
