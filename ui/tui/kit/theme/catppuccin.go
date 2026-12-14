// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Colors: Catppuccin (Latte, Mocha), https://github.com/catppuccin/palette
// MIT License, Copyright (c) 2021 Catppuccin. See NOTICE.md.

package theme

// Catppuccin uses the Latte and Mocha flavors.
var Catppuccin = Theme{Name: "catppuccin", Light: FromBase(catppuccinLatte), Dark: FromBase(catppuccinMocha)}

var catppuccinLatte = Base{
	Bg: c("#eff1f5"), Surface: c("#ccd0da"), Overlay: c("#9ca0b0"), Subtle: c("#6c6f85"), Fg: c("#4c4f69"),
	Red: c("#d20f39"), Green: c("#40a02b"), Yellow: c("#df8e1d"), Blue: c("#1e66f5"), Cyan: c("#04a5e5"), Accent: c("#8839ef"), Orange: c("#fe640b"), Magenta: c("#ea76cb"),
}

var catppuccinMocha = Base{
	Bg: c("#1e1e2e"), Surface: c("#313244"), Overlay: c("#6c7086"), Subtle: c("#a6adc8"), Fg: c("#cdd6f4"),
	Red: c("#f38ba8"), Green: c("#a6e3a1"), Yellow: c("#f9e2af"), Blue: c("#89b4fa"), Cyan: c("#89dceb"), Accent: c("#cba6f7"), Orange: c("#fab387"), Magenta: c("#f5c2e7"),
}
