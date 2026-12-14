// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package theme

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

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

// ColorChip is a chip in a color the user picked: a name from [HueNames] or
// a hex color #rrggbb. Its text is the palette's text or background color,
// whichever reads better on it. Anything else is a plain [Styles.Chip].
func (s *Styles) ColorChip(name string) lipgloss.Style {
	bg := s.Palette.Hues.Hue(name)
	if hex, ok := strings.CutPrefix(name, "#"); bg == nil && ok && len(hex) == 6 && strings.Trim(strings.ToLower(hex), "0123456789abcdef") == "" {
		bg = lipgloss.Color(name)
	}
	if bg == nil {
		return s.Chip
	}
	fg := s.Palette.Text
	if contrast(bg, s.Palette.AccentText) > contrast(bg, fg) {
		fg = s.Palette.AccentText
	}
	return lipgloss.NewStyle().Foreground(fg).Background(bg)
}

// contrast is the WCAG contrast ratio of two colors.
func contrast(a, b color.Color) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// luminance is the relative luminance of c, nil counting as black.
func luminance(c color.Color) float64 {
	if c == nil {
		return 0
	}
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 {
		x := float64(v) / 0xffff
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}
