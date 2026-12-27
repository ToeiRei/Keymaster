// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage

import (
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// HintDelay keeps hints away while the pointer only passes.
const HintDelay = 250 * time.Millisecond

// Hint returns v with a tooltip that explains it, such as the name of an
// icon or a text that is cut. For numbers behind a mark of a chart there is
// [Stage.Details].
func (s *Stage) Hint(id, text string, v gg.View) gg.View {
	return hint{id: id, v: tooltip(s.W, id, text, v)}
}

// hintView is [Stage.Hint] that shows says; text is what a screen reader says.
func (s *Stage) hintView(id, text string, says, v gg.View) gg.View {
	return hint{id: id, v: tooltip(s.W, id, text, v), says: says}
}

func tooltip(w *gg.Window, id, text string, v gg.View) gg.View {
	return gg.WithTooltip(w, gg.WithTooltipCfg{ID: id, Text: text, Delay: HintDelay, Content: []gg.View{v}})
}

// Detail is a line of [Stage.Details]; without a color it has no dot.
type Detail struct {
	Color        gg.Color
	Label, Value string
}

// Details returns the mark v of a chart, whose ID is id, with a small card
// above it as long as the pointer is on it. It is there at once: looking
// along the marks compares them.
func (s *Stage) Details(id, title string, lines []Detail, v gg.View) gg.View {
	return s.withDetails(id, title, lines, gg.FloatTopCenter, gg.FloatBottomCenter, v)
}

// TextDetails is [Stage.Details] for a text that is cut: the card begins
// where the text does. It is for a few lines; more are to be summed up.
func (s *Stage) TextDetails(id, title string, lines []Detail, v gg.View) gg.View {
	return s.withDetails(id, title, lines, gg.FloatTopLeft, gg.FloatBottomLeft, v)
}

// Beside is [Stage.Details] for the icon of a navigation without names: the
// name is to its right, next to the icon and not over the one above.
func (s *Stage) Beside(id, title string, v gg.View) gg.View {
	return s.withDetails(id, title, nil, gg.FloatMiddleRight, gg.FloatMiddleLeft, v)
}

func (s *Stage) withDetails(id, title string, lines []Detail, anchor, tie gg.FloatAttach, v gg.View) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		said := []string{title}
		for _, l := range lines {
			said = append(said, strings.TrimSpace(l.Value+" "+l.Label))
		}
		c := Bare(gg.ContainerCfg{A11YRole: gg.AccessRoleGroup, A11YCfg: gg.A11YCfg{A11YDescription: strings.Join(said, ", ")}, Spacing: gg.NoSpacing, Content: []gg.View{v}})
		path := w.EffID(id)
		shown := w.IsHovered(path)
		if p := tip(w, path, shown); shown {
			c.Content = append(c.Content, s.details(title, lines, anchor, tie, p))
		}
		return gg.Column(c)
	})
}

func (s *Stage) details(title string, lines []Detail, anchor, tie gg.FloatAttach, p float32) gg.View {
	const pad, dot, gap, between = 12, 8, 8, 20
	width := s.TextWidth(title, SizeSmall, true)
	for _, l := range lines {
		need := s.TextWidth(l.Label, SizeSmall, false)
		if l.Color != (gg.Color{}) {
			need += dot + gap
		}
		if l.Value != "" {
			need += between + s.TextWidth(l.Value, SizeSmall, true)
		}
		width = max(width, need)
	}
	content := []gg.View{s.Text(title, s.Colors.Text, SizeSmall, true)}
	for _, l := range lines {
		var line []gg.View
		if l.Color != (gg.Color{}) {
			line = append(line, gg.Row(Bare(gg.ContainerCfg{Width: dot, Height: dot, Sizing: gg.FixedFixed, Color: l.Color, Radius: gg.RadiusPx(2)})))
		}
		line = append(line, s.Text(l.Label, s.Muted, SizeSmall, false))
		if l.Value != "" {
			line = append(line, Gap(), s.Text(l.Value, s.Colors.Text, SizeSmall, true))
		}
		content = append(content, Row(width+1, gap, line...))
	}
	x, y := float32(0), float32(-8)
	if anchor == gg.FloatMiddleRight {
		x, y = 10, 0
	}
	// without any ID in it, so that it never counts as what is pointed at
	c := gg.ContainerCfg{Float: true, FloatAutoFlip: true, FloatAnchor: anchor, FloatTieOff: tie, FloatOffsetX: x, FloatOffsetY: y, FloatZIndex: 10,
		Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(8), Padding: gg.PadVH(9, pad), Spacing: gg.SpacingPx(5),
		Shadow: &gg.BoxShadow{Color: gg.RGBA(0, 0, 0, 40), OffsetY: 4, BlurRadius: 14}, Content: content}
	Enter(&c, p, 3, .98)
	return gg.Column(c)
}
