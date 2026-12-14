// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package theme

import "image/color"

// Base is a palette in the terms colorschemes publish: surfaces ordered from
// the background towards the foreground, plus a few hues.
type Base struct {
	Bg, Surface, Overlay, Subtle, Fg       color.Color
	Red, Green, Yellow, Blue, Cyan, Accent color.Color
	Orange, Magenta                        color.Color
}

// FromBase maps a base palette onto the semantic tokens.
func FromBase(b Base) Palette {
	return Palette{
		Text: b.Fg, Muted: b.Subtle, Accent: b.Accent, AccentText: b.Bg,
		Success: b.Green, Warning: b.Yellow, Error: b.Red, Info: b.Cyan,
		Border: b.Overlay, Dim: b.Surface,
		HelpKey: b.Subtle, HelpDesc: b.Overlay, HelpSep: b.Surface,
		Hues: Hues{b.Overlay, b.Red, b.Orange, b.Yellow, b.Green, b.Cyan, b.Blue, b.Magenta},
	}
}
