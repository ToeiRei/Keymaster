// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package theme

// Mono uses only the terminal's default colors plus grays.
var Mono = Theme{
	Name: "mono",
	Dark: Palette{
		Text: c("15"), Muted: c("245"), Accent: c("15"), AccentText: c("0"),
		Success: c("15"), Warning: c("15"), Error: c("15"), Info: c("15"),
		Border: c("240"), Dim: c("237"),
		HelpKey: c("250"), HelpDesc: c("243"), HelpSep: c("238"),
		Hues: Hues{c("240"), c("241"), c("242"), c("243"), c("244"), c("245"), c("246"), c("247")},
	},
	Light: Palette{
		Text: c("0"), Muted: c("242"), Accent: c("0"), AccentText: c("15"),
		Success: c("0"), Warning: c("0"), Error: c("0"), Info: c("0"),
		Border: c("248"), Dim: c("252"),
		HelpKey: c("238"), HelpDesc: c("244"), HelpSep: c("250"),
		Hues: Hues{c("248"), c("249"), c("250"), c("251"), c("252"), c("253"), c("254"), c("255")},
	},
}
