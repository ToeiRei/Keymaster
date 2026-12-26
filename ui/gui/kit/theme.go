// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// SystemTheme follows the system's light or dark appearance.
const SystemTheme = "system"

// Themes are the theme names to offer, [SystemTheme] first.
func Themes() []string { return append([]string{SystemTheme}, gg.ThemeRegisteredNames()...) }

// ApplyTheme shows the theme name; an unknown or empty name follows the
// system.
func ApplyTheme(w *gg.Window, name string) {
	if t, ok := gg.ThemeGet(name); ok && name != SystemTheme {
		w.SetTheme(t)
		return
	}
	light, _ := gg.ThemeGet("light")
	dark, _ := gg.ThemeGet("dark")
	w.FollowSystemAppearance(light, dark)
}
