// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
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

// Chip is a short name with a dot in the color called color, see [Hue]; an
// unknown color gives a gray one.
func Chip(text, color string) gg.View {
	return onStage(func(s *stage.Stage) gg.View {
		c, _ := Hue(color)
		return s.Tag(stage.Tag{Text: text, Color: c})
	})
}

// ChipToggle is a chip that turns on and off with a click or Space.
func ChipToggle(id, text, color string, on bool, toggle func(*gg.Window)) gg.View {
	return onStage(func(s *stage.Stage) gg.View {
		c, _ := Hue(color)
		return s.TagToggle(id, stage.Tag{Text: text, Color: c}, on, toggle)
	})
}

// Tone is what a color says, see [stage.Tone].
type Tone = stage.Tone

// The tones; ToneNone keeps the default color.
const (
	ToneNone  = stage.ToneNone
	ToneGood  = stage.ToneGood
	ToneWarn  = stage.ToneWarn
	ToneBad   = stage.ToneBad
	ToneMuted = stage.ToneMuted
)
