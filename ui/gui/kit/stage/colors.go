// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file has the colors of charts, drawings and previews, so that no page
// names a color itself.

package stage

import gg "github.com/go-gui-org/go-gui/gui"

// OnFill is the color of what is drawn on [Stage.Fill], for a [Picture].
const OnFill = "#ffffff"

// Palette are the colors of charts. They mark areas only, never text.
type Palette struct {
	Series1, Series2, Good, Warn, Bad, Light, Inactive gg.Color
}

// Charts are the colors of charts in the theme s draws in.
func (s *Stage) Charts() Palette {
	if s.Dark {
		return Palette{rgb(0x5b8cf0), rgb(0xcf6d17), rgb(0x2f9e6e), rgb(0xf3c56b), rgb(0xe06058), rgb(0x97b8ff), rgb(0x7d8796)}
	}
	return Palette{rgb(0x2857c5), rgb(0xd9730d), rgb(0x1c6b47), rgb(0xb47d00), rgb(0xb3261e), rgb(0x5b84dc), rgb(0x828c9c)}
}

// Shades go from few to many, in red for what failed.
func (s *Stage) Shades(failed bool) [4]gg.Color {
	shades := [4]uint32{0xbccdf5, 0x85a3e8, 0x4a74d4, 0x1e3f96}
	switch {
	case failed && s.Dark:
		shades = [4]uint32{0x5c2723, 0x963b35, 0xe06058, 0xf7b0ab}
	case failed:
		shades = [4]uint32{0xf4c3c0, 0xe7837d, 0xcf4a43, 0x8f1d17}
	case s.Dark:
		shades = [4]uint32{0x233c72, 0x3259ad, 0x5b8cf0, 0xa9c3fb}
	}
	return [4]gg.Color{rgb(shades[0]), rgb(shades[1]), rgb(shades[2]), rgb(shades[3])}
}

// Look are the colors of a theme for a small picture of it, whichever one is
// shown.
type Look struct{ Back, Side, Card, Line, Bar, Mark string }

// LookOf is the light or the dark theme.
func LookOf(dark bool) Look {
	if dark {
		return Look{"#17191d", "#0f1114", "#24282e", "#3a4049", "#7d8796", "#5b8cf0"}
	}
	return Look{"#fbfbfc", "#eef0f4", "#ffffff", "#dfe3ea", "#828c9c", "#2857c5"}
}
