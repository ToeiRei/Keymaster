// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Colors: gruvbox, https://github.com/morhetz/gruvbox
// MIT/X11 License. See NOTICE.md.

package theme

// Gruvbox uses the medium contrast backgrounds.
var Gruvbox = Theme{Name: "gruvbox", Light: FromBase(gruvboxLight), Dark: FromBase(gruvboxDark)}

var gruvboxLight = Base{
	Bg: c("#fbf1c7"), Surface: c("#ebdbb2"), Overlay: c("#bdae93"), Subtle: c("#7c6f64"), Fg: c("#3c3836"),
	Red: c("#9d0006"), Green: c("#79740e"), Yellow: c("#b57614"), Blue: c("#076678"), Cyan: c("#427b58"), Accent: c("#af3a03"), Orange: c("#af3a03"), Magenta: c("#8f3f71"),
}

var gruvboxDark = Base{
	Bg: c("#282828"), Surface: c("#3c3836"), Overlay: c("#665c54"), Subtle: c("#a89984"), Fg: c("#ebdbb2"),
	Red: c("#fb4934"), Green: c("#b8bb26"), Yellow: c("#fabd2f"), Blue: c("#83a598"), Cyan: c("#8ec07c"), Accent: c("#fe8019"), Orange: c("#fe8019"), Magenta: c("#d3869b"),
}
