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
	// Hues color things the user tells apart by color, such as tags.
	Hues Hues
}

// Hues are the named colors a user can pick, in the order of [HueNames].
type Hues struct {
	Gray, Red, Orange, Yellow, Green, Cyan, Blue, Magenta color.Color
}

// HueNames are the names [Styles.ColorChip] takes besides hex colors.
var HueNames = []string{"gray", "red", "orange", "yellow", "green", "cyan", "blue", "magenta"}

// Hue returns the hue called name, or nil.
func (h Hues) Hue(name string) color.Color {
	switch name {
	case "gray":
		return h.Gray
	case "red":
		return h.Red
	case "orange":
		return h.Orange
	case "yellow":
		return h.Yellow
	case "green":
		return h.Green
	case "cyan":
		return h.Cyan
	case "blue":
		return h.Blue
	case "magenta":
		return h.Magenta
	}
	return nil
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

// Derive returns a copy named name with f applied to both palettes.
func (t Theme) Derive(name string, f func(p *Palette, dark bool)) Theme {
	t.Name = name
	f(&t.Light, false)
	f(&t.Dark, true)
	return t
}

// Find returns the theme called name.
func Find(ts []Theme, name string) (Theme, bool) {
	for _, t := range ts {
		if t.Name == name {
			return t, true
		}
	}
	return Theme{}, false
}
