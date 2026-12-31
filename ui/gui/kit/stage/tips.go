// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the tooltips, from short hints to small cards with details.

package stage

import (
	"slices"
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

// Tip is a tooltip with parts, for what a line leaves out: a Title with its
// Badge, Sub below it, Facts such as when and by whom, and what is wrong, told
// by Why and in small print by Fine. All but Title may be empty.
type Tip struct {
	Title, Sub, Badge string
	Tone              Tone
	Facts             []string
	Why, Hint, Fine   string
}

func (t Tip) text() string {
	parts := slices.Concat([]string{t.Title, t.Badge, t.Sub}, t.Facts, []string{t.Why, t.Hint, t.Fine})
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), "\n")
}

// Explain returns v with the tooltip t.
func (s *Stage) Explain(id string, t Tip, v gg.View) gg.View {
	return s.hintView(id, t.text(), gg.ViewFunc(func(*gg.Window) gg.View { return s.tipCard(t) }), v)
}

func (s *Stage) tipCard(t Tip) gg.View {
	// the toolkit makes no tooltip wider
	const least, most, gap = 200, 264, 16
	fits := func(text string, size float32, bold bool) float32 {
		if text == "" {
			return 0
		}
		return s.TextWidth(text, size, bold) + 1
	}
	title, end := fits(t.Title, SizeText, true), float32(0)
	if t.Badge != "" {
		end = s.PillWidth(t.Badge) + gap
	}
	facts := strings.Join(t.Facts, "  ·  ")
	width := min(most, max(least, title+end, fits(t.Sub, SizeSmall, false), fits(facts, SizeSmall, false), fits(t.Why, SizeSmall, true), fits(t.Hint, SizeSmall, false)))
	head := []gg.View{s.Paragraph(t.Title, s.Colors.Text, SizeText, true, width-end)}
	if t.Badge != "" {
		head = append(head, Gap(), s.Badge(t.Badge, t.Tone))
	}
	lines := []gg.View{Row(width, 0, head...)}
	if t.Sub != "" {
		lines = append(lines, s.Paragraph(t.Sub, s.Colors.Text, SizeSmall, false, width))
	}
	if facts != "" {
		lines = append(lines, s.Paragraph(facts, s.Muted, SizeSmall, false, width))
	}
	parts := []gg.View{Column(width, 4, lines...)}
	if t.Why != "" || t.Fine != "" {
		var why []gg.View
		if t.Why != "" {
			fg, _ := s.Tone(t.Tone)
			why = append(why, s.Paragraph(t.Why, fg, SizeSmall, true, width))
		}
		if t.Hint != "" {
			why = append(why, s.Paragraph(t.Hint, s.Colors.Text, SizeSmall, false, width))
		}
		if t.Fine != "" {
			why = append(why, s.Paragraph(t.Fine, s.Muted, SizeSmall, false, width))
		}
		// the line goes from edge to edge of the card
		const over = 14
		line := gg.Canvas(Bare(gg.ContainerCfg{Width: width, Height: .5, Sizing: gg.FixedFixed, Content: []gg.View{
			At(-over, 0, gg.Row(Bare(gg.ContainerCfg{Width: width + 2*over, Height: .5, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Color: s.Colors.Line})))}}))
		parts = append(parts, line, Column(width, 4, why...))
	}
	return gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.PadVH(4, 4), Spacing: gg.SpacingPx(10), Content: parts}))
}

// Said is a text with a part that has the tooltip Tip, such as "3 days ago"
// with the exact time. ID is that of the tooltip.
type Said struct{ Text, Part, ID, Tip string }

// Say is a [Stage.Paragraph] whose part with a tooltip is underlined and never
// broken over two lines.
func (s *Stage) Say(t Said, c gg.Color, size, width float32) gg.View {
	const fixed = "\u00a0"
	part := strings.ReplaceAll(t.Part, " ", fixed)
	before, after, ok := strings.Cut(t.Text, t.Part)
	if t.Part == "" || t.Tip == "" || !ok {
		return s.Paragraph(t.Text, c, size, false, width)
	}
	lines := s.Lines(before+part+after, size, false, width)
	views := make([]gg.View, len(lines))
	for i, l := range lines {
		views[i] = s.Text(l, c, size, false)
		if a, b, ok := strings.Cut(l, part); ok {
			under := gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Spacing: gg.NoSpacing, Content: []gg.View{s.Text(part, s.Colors.Text, size, false),
				gg.Row(Bare(gg.ContainerCfg{Width: s.TextWidth(part, size, false), Height: 1, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Color: Faint(s.Control, .5)}))}}))
			views[i] = gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Spacing: gg.NoSpacing, Content: []gg.View{s.Text(a, c, size, false), s.Hint(t.ID, t.Tip, under), s.Text(b, c, size, false)}}))
			part = "\x00" // once
		}
	}
	return gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Spacing: gg.SpacingPx(2), Content: views}))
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
