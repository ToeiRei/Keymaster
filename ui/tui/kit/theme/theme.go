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

var c = lipgloss.Color
