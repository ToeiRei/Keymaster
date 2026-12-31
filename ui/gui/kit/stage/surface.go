// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws cards and the rows, facts and settings inside them.

package stage

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// Pad is the room between the edge of a card and what is in it, Rest the least
// room between a line and what is above or below it. A line itself has no room
// at its ends: it goes from edge to edge of what it divides.
const (
	Pad  = 16
	Rest = 12
)

// headHeight is the height of the title of a [Stage.Sheet].
const headHeight = 48

// Divided puts a line between views, which are as wide as what they are in.
func (s *Stage) Divided(views ...gg.View) []gg.View {
	out := make([]gg.View, 0, 2*len(views))
	for i, v := range views {
		if i > 0 {
			out = append(out, s.Line())
		}
		out = append(out, v)
	}
	return out
}

// Inset is a part of a card with room around it; what is in it is width-2*[Pad]
// wide.
func Inset(width, spacing float32, views ...gg.View) gg.View {
	return gg.Column(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadAll(Pad), Spacing: gg.SpacingPx(spacing), Content: views}))
}

// Sheet is a card of parts with a line between them: [Inset]s, or rows such as
// [Stage.ListRow], which bring their own room. Title, unless empty, is a part
// above them with end, which may be nil, at its right end.
func (s *Stage) Sheet(width float32, title string, end gg.View, parts ...gg.View) gg.ContainerCfg {
	if title != "" {
		parts = append([]gg.View{s.SheetHead(width, title, end)}, parts...)
	}
	return s.Card(width, s.Divided(parts...)...)
}

// SheetHead is the title of a [Stage.Sheet].
func (s *Stage) SheetHead(width float32, title string, end gg.View) gg.View {
	head := []gg.View{s.Text(title, s.Colors.Text, SizeText, true), Gap()}
	if end != nil {
		head = append(head, end)
	}
	return gg.Row(Bare(gg.ContainerCfg{Width: width, MinHeight: headHeight, Sizing: gg.FixedFit, Padding: gg.PadVH(6, Pad), VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(8), Content: head}))
}

// Panel is a [Stage.Sheet] with one part around views.
func (s *Stage) Panel(width float32, title string, end gg.View, views ...gg.View) gg.View {
	return gg.Column(s.Sheet(width, title, end, Inset(width, Rest, views...)))
}

// ListLine is a row of a [Stage.Sheet] that does nothing itself.
func ListLine(width, minHeight float32, views ...gg.View) gg.View {
	return gg.Row(Bare(gg.ContainerCfg{Width: width, MinHeight: minHeight, Sizing: gg.FixedFit, Padding: gg.PadVH(Rest, Pad), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: views}))
}

// ListRow is a row of a [Stage.Sheet] one can click, from edge to edge of it.
func (s *Stage) ListRow(id, label string, width, minHeight float32, do func(*gg.Window), views ...gg.View) gg.View {
	c := Bare(gg.ContainerCfg{Width: width, MinHeight: minHeight, Sizing: gg.FixedFit, Radius: gg.NoRadius, Padding: gg.PadVH(8, Pad), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: views})
	return s.rowButton(id, label, false, do, c)
}

// Facts are labels with their values at the right end, rows of a card width
// wide with a line between them.
func (s *Stage) Facts(width float32, facts ...[2]string) gg.View {
	all := make([]Fact, len(facts))
	for i, f := range facts {
		all[i] = Fact{Label: f[0], Said: Said{Text: f[1]}}
	}
	return s.FactsSaid(width, all...)
}

// Fact is a label with what is said about it, see [Stage.FactsSaid].
type Fact struct {
	Label string
	Said
}

// FactsSaid are [Stage.Facts] whose values may have a part with a tooltip.
func (s *Stage) FactsSaid(width float32, facts ...Fact) gg.View {
	inner := width - 2*Pad
	views := make([]gg.View, len(facts))
	for i, f := range facts {
		label := s.Text(f.Label, s.Muted, SizeText, false)
		room := inner - s.TextWidth(f.Label, SizeText, false) - 24
		value := s.Say(f.Said, s.Colors.Text, SizeText, max(room, inner/2))
		views[i] = ListLine(width, 44, label, Gap(), value)
	}
	return Column(width, 0, s.Divided(views...)...)
}

// Setting is a row of a [Stage.Sheet]: what one sets with a hint, and control,
// wide wide, at the right end, or below where that is too narrow.
func (s *Stage) Setting(width float32, icon, label, hint string, control gg.View, wide float32) gg.View {
	const tile, least = 36, 160
	inner := width - 2*Pad
	text := inner - tile - 12
	beside := text-wide-16 >= least
	if beside {
		text -= wide + 16
	}
	texts := []gg.View{s.Paragraph(label, s.Colors.Text, SizeText, true, text)}
	if hint != "" {
		texts = append(texts, s.Paragraph(hint, s.Muted, SizeSmall, false, text))
	}
	about := Row(0, 12, s.Tile(icon, tile, s.Accent, s.Selected), Column(text, 2, texts...))
	if beside {
		return gg.Row(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.PadAll(Pad), Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle, Content: []gg.View{about, Gap(), control}}))
	}
	return Inset(width, Rest, about, control)
}
