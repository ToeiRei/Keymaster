// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package theme

// Default carries over the colors the TUI used before themes existed.
var Default = Theme{
	Name: "default",
	Dark: Palette{
		Text: c("7"), Muted: c("8"), Accent: c("#8655B1"), AccentText: c("#000000"),
		Success: c("10"), Warning: c("3"), Error: c("1"), Info: c("6"),
		Border: c("8"), Dim: c("#3C3C3C"),
		HelpKey: c("#626262"), HelpDesc: c("#4A4A4A"), HelpSep: c("#3C3C3C"),
	},
	Light: Palette{
		Text: c("0"), Muted: c("8"), Accent: c("#8655B1"), AccentText: c("#FFFFFF"),
		Success: c("2"), Warning: c("3"), Error: c("1"), Info: c("6"),
		Border: c("8"), Dim: c("#DDDADA"),
		HelpKey: c("#909090"), HelpDesc: c("#B2B2B2"), HelpSep: c("#DADADA"),
	},
}

// All lists the built-in themes in display order.
var All = []Theme{Default, Mono}
