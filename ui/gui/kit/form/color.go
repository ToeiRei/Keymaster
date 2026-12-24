// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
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

func (c *Color) view(*gg.Window) gg.View {
	chips := []gg.View{kit.ChipToggle(ColorChipID(c.id, ""), c.autoLabel, c.auto(), *c.value == "", func(*gg.Window) { c.pick("") })}
	for _, h := range kit.Hues {
		chips = append(chips, kit.ChipToggle(ColorChipID(c.id, h), h, h, *c.value == h, func(*gg.Window) { c.pick(h) }))
	}
	input := gg.Input(gg.InputCfg{
		ID:          c.id,
		Text:        c.input,
		Placeholder: "#rrggbb",
		Width:       140,
		A11YCfg:     gg.A11YCfg{A11YLabel: c.label},
		OnTextChanged: func(s string, _ gg.EventCtx) {
			c.input, c.msg = s, ""
			if s != "" {
				*c.value = strings.TrimSpace(s)
			}
		},
	})
	row := gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, VAlign: gg.VAlignMiddle, Content: append(chips, input)})
	return labelled(c.label, row, c.msg)
}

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
