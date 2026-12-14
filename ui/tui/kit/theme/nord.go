// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Colors: Nord, https://github.com/nordtheme/nord
// MIT License, Copyright (c) 2016-present Sven Greb. See NOTICE.md.

package theme

// Nord uses Snow Storm as light and Polar Night as dark background.
var Nord = Theme{Name: "nord", Light: FromBase(nordLight), Dark: FromBase(nordDark)}

var nordLight = Base{
	Bg: c("#eceff4"), Surface: c("#d8dee9"), Overlay: c("#4c566a"), Subtle: c("#434c5e"), Fg: c("#2e3440"),
	Red: c("#bf616a"), Green: c("#a3be8c"), Yellow: c("#d08770"), Blue: c("#81a1c1"), Cyan: c("#81a1c1"), Accent: c("#5e81ac"), Orange: c("#d08770"), Magenta: c("#b48ead"),
}

var nordDark = Base{
	Bg: c("#2e3440"), Surface: c("#3b4252"), Overlay: c("#4c566a"), Subtle: c("#d8dee9"), Fg: c("#eceff4"),
	Red: c("#bf616a"), Green: c("#a3be8c"), Yellow: c("#ebcb8b"), Blue: c("#81a1c1"), Cyan: c("#8fbcbb"), Accent: c("#88c0d0"), Orange: c("#d08770"), Magenta: c("#b48ead"),
}
