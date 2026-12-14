// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Colors: Tokyo Night (Day, Night), https://github.com/folke/tokyonight.nvim
// Apache License 2.0, by Folke Lemaitre. See NOTICE.md.

package theme

// TokyoNight uses the Day and Night styles.
var TokyoNight = Theme{Name: "tokyo-night", Light: FromBase(tokyoNightDay), Dark: FromBase(tokyoNightNight)}

var tokyoNightDay = Base{
	Bg: c("#e1e2e7"), Surface: c("#b7c1e3"), Overlay: c("#a1a6c5"), Subtle: c("#6172b0"), Fg: c("#3760bf"),
	Red: c("#f52a65"), Green: c("#587539"), Yellow: c("#8c6c3e"), Blue: c("#2e7de9"), Cyan: c("#007197"), Accent: c("#2e7de9"), Orange: c("#b15c00"), Magenta: c("#9854f1"),
}

var tokyoNightNight = Base{
	Bg: c("#1a1b26"), Surface: c("#292e42"), Overlay: c("#545c7e"), Subtle: c("#a9b1d6"), Fg: c("#c0caf5"),
	Red: c("#f7768e"), Green: c("#9ece6a"), Yellow: c("#e0af68"), Blue: c("#7aa2f7"), Cyan: c("#7dcfff"), Accent: c("#7aa2f7"), Orange: c("#ff9e64"), Magenta: c("#bb9af7"),
}
