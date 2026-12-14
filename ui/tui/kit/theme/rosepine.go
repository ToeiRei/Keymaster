// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Colors: Rosé Pine (Dawn, Main), https://github.com/rose-pine/rose-pine-palette
// MIT License, Copyright (c) mvllow. See NOTICE.md.

package theme

// RosePine uses the Dawn and Main variants. The palette has no green; pine
// stands in for success.
var RosePine = Theme{Name: "rose-pine", Light: FromBase(rosePineDawn), Dark: FromBase(rosePineMain)}

var rosePineDawn = Base{
	Bg: c("#faf4ed"), Surface: c("#f2e9e1"), Overlay: c("#9893a5"), Subtle: c("#797593"), Fg: c("#464261"),
	Red: c("#b4637a"), Green: c("#286983"), Yellow: c("#ea9d34"), Blue: c("#286983"), Cyan: c("#56949f"), Accent: c("#907aa9"), Orange: c("#d7827e"), Magenta: c("#907aa9"),
}

var rosePineMain = Base{
	Bg: c("#191724"), Surface: c("#26233a"), Overlay: c("#6e6a86"), Subtle: c("#908caa"), Fg: c("#e0def4"),
	Red: c("#eb6f92"), Green: c("#31748f"), Yellow: c("#f6c177"), Blue: c("#31748f"), Cyan: c("#9ccfd8"), Accent: c("#c4a7e7"), Orange: c("#ebbcba"), Magenta: c("#c4a7e7"),
}
