// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"strings"
	"sync"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// The theme names.
const (
	// SystemTheme follows the system's light or dark appearance.
	SystemTheme = "system"
	LightTheme  = "light"
	DarkTheme   = "dark"
)

// Themes are the theme names to offer, [SystemTheme] first.
func Themes() []string { return []string{SystemTheme, LightTheme, DarkTheme} }

var themes = sync.OnceValue(func() [2]gg.Theme {
	light, dark := stage.Themes()
	gg.ThemeRegister(light)
	gg.ThemeRegister(dark)
	return [2]gg.Theme{light, dark}
})

// ThemeName is the one of [Themes] for a name from the settings: go-gui's
// own themes, which could be chosen once, become light or dark.
func ThemeName(name string) string {
	switch {
	case name == "" || name == SystemTheme:
		return SystemTheme
	case strings.HasSuffix(name, DarkTheme):
		return DarkTheme
	case name == LightTheme:
		return LightTheme
	}
	if _, ok := gg.ThemeGet(name); ok {
		return LightTheme
	}
	return SystemTheme
}

// ApplyTheme shows the theme name; an unknown or empty name follows the
// system. The system is told, or it draws the edge and the buttons of a light
// window as those of a dark one.
func ApplyTheme(w *gg.Window, name string) {
	t := themes()
	switch ThemeName(name) {
	case LightTheme:
		w.SetTheme(t[0])
		w.TitlebarDark(false)
	case DarkTheme:
		w.SetTheme(t[1])
		w.TitlebarDark(true)
	default:
		w.FollowSystemAppearance(t[0], t[1])
	}
}
