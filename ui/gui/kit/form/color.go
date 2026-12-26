// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Color picks a color: "" for the automatic one, one of [kit.Hues] as a
// chip, or #rrggbb typed in.
type Color struct {
	id, label, autoLabel string
	value                *string
	auto                 func() string
	normalize            func(string) (string, error)
	input, msg           string
}

// [Color] implements [Field]
var _ Field = (*Color)(nil)

// NewColor is a color field for value; its first chip, autoLabel, stands
// for "" and shows the color auto returns.
func NewColor(id, label string, value *string, autoLabel string, auto func() string) *Color {
	c := &Color{id: id, label: label, value: value, autoLabel: autoLabel, auto: auto}
	if strings.HasPrefix(*value, "#") {
		c.input = *value
	}
	return c
}

// Normalize cleans up the color when saving, or refuses it, e.g. a
// malformed one typed in.
func (c *Color) Normalize(fn func(string) (string, error)) *Color { c.normalize = fn; return c }

// ID is the ID of the field for a typed color.
func (c *Color) ID() string { return c.id }

// ColorChipID is the ID of the chip of name in the [Color] field called
// id; "" is the automatic one.
func ColorChipID(id, name string) string {
	if name == "" {
		name = "auto"
	}
	return id + "_" + name
}

func (c *Color) pick(name string) {
	*c.value, c.input, c.msg = name, "", ""
}

func (c *Color) view(s *stage.Stage, width float32) gg.View {
	swatch := func(name, label, color string) gg.View {
		hue, _ := kit.Hue(color)
		return s.Swatch(ColorChipID(c.id, name), label, hue, *c.value == name, name == "", func(*gg.Window) { c.pick(name) })
	}
	chips := []gg.View{swatch("", c.autoLabel, c.auto())}
	for _, h := range kit.Hues {
		chips = append(chips, swatch(h, i18n.T("gui.hue."+h), h))
	}
	chips = append(chips, s.Input(stage.Input{
		ID:          c.id,
		Value:       c.input,
		Placeholder: "#rrggbb",
		Label:       c.label,
		Width:       120,
		Bad:         c.msg != "",
		Change: func(_ *gg.Window, v string) {
			c.input, c.msg = v, ""
			if v != "" {
				*c.value = strings.TrimSpace(v)
			}
		},
	}))
	return s.Labelled(c.label, stage.Flow(width, 8, chips...), "", c.msg, width)
}

func (c *Color) state() string { return *c.value + "\n" + c.input }

func (c *Color) validate() string {
	c.msg = ""
	if c.normalize != nil {
		v, err := c.normalize(*c.value)
		if err != nil {
			c.msg = err.Error()
			return c.msg
		}
		*c.value = v
	}
	return c.msg
}
