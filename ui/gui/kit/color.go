// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"math"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Hues are the color names [Hue] knows besides #rrggbb, in picking order.
var Hues = []string{"gray", "red", "orange", "yellow", "green", "cyan", "blue", "magenta"}

// hues are mid tones, so chips read on light and dark themes alike.
var hues = map[string]gg.Color{
	"gray":    gg.RGB(0x6b, 0x72, 0x80),
	"red":     gg.RGB(0xdc, 0x26, 0x26),
	"orange":  gg.RGB(0xea, 0x58, 0x0c),
	"yellow":  gg.RGB(0xca, 0x8a, 0x04),
	"green":   gg.RGB(0x16, 0xa3, 0x4a),
	"cyan":    gg.RGB(0x08, 0x91, 0xb2),
	"blue":    gg.RGB(0x25, 0x63, 0xeb),
	"magenta": gg.RGB(0xc0, 0x26, 0xd3),
}

// Hue is the color called name: one of [Hues] or #rrggbb; false for
// anything else.
func Hue(name string) (gg.Color, bool) {
	if c, ok := hues[name]; ok {
		return c, true
	}
	if strings.HasPrefix(name, "#") && len(name) == 7 {
		return gg.ColorFromHex(name)
	}
	return gg.Color{}, false
}

// OnColor is the text color that reads better on bg: white or near black.
func OnColor(bg gg.Color) gg.Color {
	light, dark := gg.RGB(0xff, 0xff, 0xff), gg.RGB(0x11, 0x18, 0x27)
	if contrast(bg, dark) > contrast(bg, light) {
		return dark
	}
	return light
}

// contrast is the WCAG contrast ratio of two colors.
func contrast(a, b gg.Color) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func luminance(c gg.Color) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// Chip is text on a background in the color called color, see [Hue]; an
// unknown color gives a plain chip.
func Chip(text, color string) gg.View {
	t := gg.CurrentTheme()
	bg, ok := Hue(color)
	style := t.TextStyleDef
	if ok {
		style.Color = OnColor(bg)
	} else {
		bg = t.ColorPanel
	}
	return gg.Row(gg.ContainerCfg{
		Color:   bg,
		Radius:  gg.RadiusSmall,
		Padding: gg.PaddingTwoFive,
		Content: []gg.View{gg.Text(gg.TextCfg{Text: text, TextStyle: style, Mode: gg.TextModeSingleLine})},
	})
}

// Ring is text in a thin outline in the color called color, see [Hue]: a
// quieter chip, as [ChipToggle] shows when off.
func Ring(text, color string) gg.View {
	t := gg.CurrentTheme()
	hue, ok := Hue(color)
	if !ok {
		hue = t.ColorBorder
	}
	return gg.Row(gg.ContainerCfg{
		ColorBorder: hue,
		SizeBorder:  gg.BorderPx(1),
		Radius:      gg.RadiusSmall,
		Padding:     gg.PaddingTwoFive,
		Content:     []gg.View{gg.Text(gg.TextCfg{Text: text, TextStyle: t.TextStyleDef, Mode: gg.TextModeSingleLine})},
	})
}

// ChipToggle is a chip that turns on and off with a click or Space: filled
// in its color while on, outlined in it while off.
func ChipToggle(id, text, color string, on bool, toggle func(*gg.Window)) gg.View {
	t := gg.CurrentTheme()
	hue, ok := Hue(color)
	if !ok {
		hue = t.ColorBorder
	}
	style, bg := t.TextStyleDef, gg.ColorTransparent
	state := gg.AccessState(0)
	if on {
		style.Color, bg, state = OnColor(hue), hue, gg.AccessStateChecked
	}
	return gg.Row(gg.ContainerCfg{
		ID:           id,
		Color:        bg,
		ColorBorder:  hue,
		SizeBorder:   gg.BorderPx(1),
		Radius:       gg.RadiusSmall,
		Padding:      gg.PaddingTwoFive,
		Focusable:    true,
		ClickOnSpace: true,
		A11YRole:     gg.AccessRoleCheckbox,
		A11YState:    state,
		A11YCfg:      gg.A11YCfg{A11YLabel: text},
		OnClick:      func(ctx gg.EventCtx) { toggle(ctx.Window); ctx.Consume() },
		Content:      []gg.View{gg.Text(gg.TextCfg{Text: text, TextStyle: style, Mode: gg.TextModeSingleLine})},
	})
}

// Tone is how text stands out, in the theme's colors.
type Tone int

// The tones; ToneNone keeps the default color.
const (
	ToneNone Tone = iota
	ToneGood
	ToneWarn
	ToneBad
	ToneMuted
)

// Color is the text color of the tone; false for ToneNone.
func (tn Tone) Color() (gg.Color, bool) {
	t := gg.CurrentTheme()
	switch tn {
	case ToneGood:
		return t.TextStyleSuccess.Color, true
	case ToneWarn:
		return t.TextStyleWarning.Color, true
	case ToneBad:
		return t.TextStyleError.Color, true
	case ToneMuted:
		return t.TextStyleSecondary.Color, true
	}
	return gg.Color{}, false
}
