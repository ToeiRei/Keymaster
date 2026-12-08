// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package theme

// Default is the theme an app starts with unless told otherwise.
var Default = Catppuccin

// Builtin returns the built-in themes in display order.
func Builtin() []Theme {
	return []Theme{Catppuccin, Gruvbox, Nord, Solarized, RosePine, TokyoNight, Mono}
}
