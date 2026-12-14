// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Colors: Solarized, https://github.com/altercation/solarized
// MIT License, Copyright (c) 2011 Ethan Schoonover. See NOTICE.md.

package theme

// Solarized follows the official light and dark mapping.
var Solarized = Theme{Name: "solarized", Light: FromBase(solarizedLight), Dark: FromBase(solarizedDark)}

var solarizedLight = Base{
	Bg: c("#fdf6e3"), Surface: c("#eee8d5"), Overlay: c("#93a1a1"), Subtle: c("#839496"), Fg: c("#657b83"),
	Red: c("#dc322f"), Green: c("#859900"), Yellow: c("#b58900"), Blue: c("#268bd2"), Cyan: c("#2aa198"), Accent: c("#268bd2"), Orange: c("#cb4b16"), Magenta: c("#d33682"),
}

var solarizedDark = Base{
	Bg: c("#002b36"), Surface: c("#073642"), Overlay: c("#586e75"), Subtle: c("#657b83"), Fg: c("#839496"),
	Red: c("#dc322f"), Green: c("#859900"), Yellow: c("#b58900"), Blue: c("#268bd2"), Cyan: c("#2aa198"), Accent: c("#268bd2"), Orange: c("#cb4b16"), Magenta: c("#d33682"),
}
