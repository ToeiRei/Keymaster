// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file applies the app's light and dark colors to the parts that go-gui
// draws itself.

package stage

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// Themes are go-gui's light and dark themes in the stage's colors, for the
// parts go-gui draws itself: dialogs, tooltips, toasts and plain texts.
func Themes() (lightTheme, darkTheme gg.Theme) {
	return theme(gg.ThemeLight.Cfg, light), theme(gg.ThemeDark.Cfg, dark)
}

func theme(cfg gg.ThemeCfg, c Colors) gg.Theme {
	cfg.ColorBackground, cfg.ColorPanel, cfg.ColorInterior = c.Back, c.Card, c.Card
	cfg.ColorHover, cfg.ColorActive, cfg.ColorFocus = c.Hover, c.Soft, c.Card
	cfg.ColorBorder, cfg.ColorSeparator, cfg.ColorBorderFocus = c.Line, c.Line, c.Accent
	cfg.ColorTextSecondary, cfg.ColorTextLabel, cfg.ColorTextPlaceholder = c.Muted, c.Muted, c.Muted
	cfg.ColorAccent, cfg.ColorTextOnAccent = c.Fill, white
	cfg.ColorSelect, cfg.ColorTextOnSelect = c.Selected, c.Text
	cfg.ColorSuccess, cfg.ColorWarning, cfg.ColorError = c.Good, c.Warn, c.Bad
	cfg.TextStyleDef.Family, cfg.TextStyleDef.Color, cfg.TextStyleDef.Size = fontFamily, c.Text, SizeText
	cfg.SizeBorder = 1
	cfg.RadiusSmall, cfg.RadiusMedium, cfg.RadiusLarge = ButtonRadius, FieldRadius, DialogRadius
	cfg.ShadowPopover = &gg.BoxShadow{Color: gg.RGBA(0, 0, 0, 46), OffsetY: 6, BlurRadius: 20}
	cfg.ShadowDialog = &gg.BoxShadow{Color: gg.RGBA(0, 0, 0, 60), OffsetY: 16, BlurRadius: 48}
	cfg.PaddingSmall = gg.PadVH(7, 10) // of tooltips
	cfg.SizeScrollbar = 4
	// the stage shows focus itself, with a border
	cfg.FocusRing = nil
	t := gg.ThemeMaker(cfg)
	// the thumb takes the color of what is pressed, too light for it
	cfg.ColorActive = c.Control
	t.ScrollbarStyle = gg.ThemeMaker(cfg).ScrollbarStyle
	return t
}
