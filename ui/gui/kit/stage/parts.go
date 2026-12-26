// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage

import (
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Tone is what a color says.
type Tone int

// The tones.
const (
	ToneNone Tone = iota
	ToneGood
	ToneWarn
	ToneBad
	ToneMuted
)

// Tone is the color of text in t, and the area behind it.
func (s *Stage) Tone(t Tone) (fg, area gg.Color) {
	switch t {
	case ToneGood:
		return s.Good, s.GoodArea
	case ToneWarn:
		return s.Warn, s.WarnArea
	case ToneBad:
		return s.Bad, s.BadArea
	case ToneMuted:
		return s.Muted, s.Soft
	}
	return s.Colors.Text, s.Soft
}

// Badge is a short state, such as "current", in a tone.
func (s *Stage) Badge(text string, t Tone) gg.View {
	fg, area := s.Tone(t)
	return gg.Row(Bare(gg.ContainerCfg{Height: 22, Sizing: gg.FitFixed, Color: area, Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, 8), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(text, fg, SizeSmall, true)}}))
}

// Tag is a name with a color.
type Tag struct {
	Text  string
	Color gg.Color
}

const (
	tagHeight = 22
	tagMost   = 180
	tagGap    = 4
)

func (s *Stage) tagWidth(text string) float32 {
	return min(tagMost, s.TextWidth(text, SizeSmall, false)+8+6+16)
}

// Tag draws t.
func (s *Stage) Tag(t Tag) gg.View {
	c := t.Color
	if c == (gg.Color{}) {
		c = s.Control
	}
	return gg.Row(Bare(gg.ContainerCfg{Height: tagHeight, Sizing: gg.FitFixed, Color: s.Soft, Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, 8), Spacing: gg.SpacingPx(6), VAlign: gg.VAlignMiddle,
		Content: []gg.View{Dot(c), s.Text(s.Short(t.Text, SizeSmall, false, tagMost-30), s.Colors.Text, SizeSmall, false)}}))
}

// TagToggle is a [Stage.Tag] that turns on and off with a click or Space.
func (s *Stage) TagToggle(id string, t Tag, on bool, toggle func(*gg.Window)) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		hue := t.Color
		if hue == (gg.Color{}) {
			hue = s.Control
		}
		c := gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, A11YRole: gg.AccessRoleCheckbox, A11YCfg: gg.A11YCfg{A11YLabel: t.Text}, Height: 28, Sizing: gg.FitFixed,
			Color: s.Colors.Card, ColorBorder: s.Field, SizeBorder: gg.BorderPx(1), Radius: gg.RadiusPx(7), Padding: gg.PadVH(0, 9), Spacing: gg.SpacingPx(7), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
			OnClick: func(ctx gg.EventCtx) { toggle(ctx.Window); ctx.Consume() }}
		mark, fg := Dot(hue), s.Colors.Text
		if on {
			c.Color, c.ColorBorder, c.Hover, c.A11YState = s.Selected, s.Accent, gg.HoverStyle{}, gg.AccessStateChecked
			fg = s.Accent
		}
		c.Content = []gg.View{mark, s.Text(s.Short(t.Text, SizeSmall, on, 240), fg, SizeSmall, on)}
		if on {
			c.Content = append(c.Content, s.Icon(IconCheck, 14, s.Accent))
		}
		if Focused(w, w.EffID(id)) {
			c.Shadow = s.ring(1.5)
		}
		return gg.Row(c)
	})
}

// Swatch is a round color to pick; its name is a tooltip or, if named, beside
// it.
func (s *Stage) Swatch(id, name string, hue gg.Color, on, named bool, pick func(*gg.Window)) gg.View {
	view := gg.ViewFunc(func(w *gg.Window) gg.View {
		dot := Bare(gg.ContainerCfg{Width: 20, Height: 20, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(10), Color: hue, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle})
		c := gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, A11YRole: gg.AccessRoleRadioButton, A11YCfg: gg.A11YCfg{A11YLabel: name}, Width: 32, Height: 32, Sizing: gg.FixedFixed, Color: gg.ColorTransparent, SizeBorder: gg.NoBorder,
			Radius: gg.RadiusPx(16), Padding: gg.NoPadding, Spacing: gg.SpacingPx(8), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Soft},
			OnClick: func(ctx gg.EventCtx) { pick(ctx.Window); ctx.Consume() }}
		if on {
			dot.Content = []gg.View{s.icon(IconCheck, 12, 3, white)}
			c.ColorBorder, c.SizeBorder, c.A11YState = s.Accent, gg.BorderPx(2), gg.AccessStateChecked
		}
		c.Content = []gg.View{gg.Row(dot)}
		if named {
			c.Sizing, c.Padding = gg.FitFixed, gg.NewPadding(0, 12, 0, 6)
			c.Content = append(c.Content, s.Text(name, s.Colors.Text, SizeSmall, on))
		}
		if Focused(w, w.EffID(id)) {
			c.Shadow = s.ring(1.5)
		}
		return gg.Row(c)
	})
	if named {
		return view
	}
	return s.Hint(id+"_tip", name, view)
}

// Tags is as many of tags as fit a line of width, and "+n" with the others
// in a tooltip. id is that of the "+n".
func (s *Stage) Tags(id string, tags []Tag, width float32) gg.View {
	if len(tags) == 0 {
		return Row(0, 0)
	}
	const more = 38
	n, used := 0, float32(0)
	for i, t := range tags {
		need := s.tagWidth(t.Text)
		if i > 0 {
			need += tagGap
		}
		room := width - used - need
		if i < len(tags)-1 {
			room -= more + tagGap
		}
		if room < 0 {
			break
		}
		used += need
		n++
	}
	views := make([]gg.View, 0, n+1)
	for _, t := range tags[:n] {
		views = append(views, s.Tag(t))
	}
	if n < len(tags) {
		rest := make([]string, 0, len(tags)-n)
		for _, t := range tags[n:] {
			rest = append(rest, t.Text)
		}
		views = append(views, s.Hint(id, strings.Join(rest, "\n"),
			gg.Row(gg.ContainerCfg{Height: tagHeight, Sizing: gg.FitFixed, Color: gg.ColorTransparent, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(1), Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, 7), VAlign: gg.VAlignMiddle,
				Content: []gg.View{s.Text("+"+strconv.Itoa(len(tags)-n), s.Muted, SizeSmall, true)}})))
	}
	return Row(0, tagGap, views...)
}

// AllTags shows every tag, in as many lines as it takes.
func (s *Stage) AllTags(tags []Tag, width float32) gg.View {
	views := make([]gg.View, len(tags))
	for i, t := range tags {
		views[i] = s.Tag(t)
	}
	return Flow(width, tagGap, views...)
}

// Flow lines views up and wraps them at width.
func Flow(width, spacing float32, views ...gg.View) gg.View {
	return gg.Wrap(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(spacing), VAlign: gg.VAlignMiddle, Content: views}))
}

// Panel is a [Stage.Card] with room around its content and, unless empty, a
// title; end is at the right end of the title's row and may be nil.
func (s *Stage) Panel(width float32, title string, end gg.View, views ...gg.View) gg.View {
	var content []gg.View
	if title != "" {
		head := []gg.View{s.Text(title, s.Colors.Text, SizeText, true), Gap()}
		if end != nil {
			head = append(head, end)
		}
		content = append(content, gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFit, MinHeight: 22, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(8), Content: head})))
	}
	c := s.Card(width, append(content, views...)...)
	c.Padding, c.Spacing = gg.PadAll(16), gg.SpacingPx(12)
	// a list opening from a field in it must not be cut off
	c.Clip, c.ClipContents = false, false
	return gg.Column(c)
}

// Section is the heading of a part of a page.
func (s *Stage) Section(title string) gg.View { return s.Text(title, s.Colors.Text, 17, true) }

// Facts are labels with their values at the right end, a line between them.
func (s *Stage) Facts(width float32, facts ...[2]string) gg.View {
	var views []gg.View
	for i, f := range facts {
		if i > 0 {
			views = append(views, s.Line())
		}
		label := s.Text(f[0], s.Muted, SizeText, false)
		room := width - s.TextWidth(f[0], SizeText, false) - 16
		value := s.Paragraph(f[1], s.Colors.Text, SizeText, false, max(room, width/2))
		views = append(views, gg.Row(Bare(gg.ContainerCfg{Width: width, MinHeight: 36, Sizing: gg.FixedFit, Padding: gg.PadVH(8, 0), VAlign: gg.VAlignMiddle, Content: []gg.View{label, Gap(), value}})))
	}
	return Column(width, 0, views...)
}

// Banner tells something about the whole page: a title, a text and buttons,
// which may be left out.
func (s *Stage) Banner(width float32, t Tone, icon, title, text string, buttons ...gg.View) gg.View {
	fg, area := s.Tone(t)
	if t == ToneNone {
		fg, area = s.Accent, s.Selected
	}
	inner := width - 32 - 18 - 12
	tight := width < 560
	if len(buttons) > 0 && !tight {
		inner -= 220
	}
	texts := []gg.View{s.Paragraph(title, fg, SizeText, true, inner)}
	if text != "" {
		texts = append(texts, s.Paragraph(text, fg, SizeSmall, false, inner))
	}
	c := Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Color: area, Radius: gg.RadiusPx(10), Padding: gg.PadVH(12, 16), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, A11YRole: gg.AccessRoleGroup, A11YCfg: gg.A11YCfg{A11YLabel: title}})
	switch {
	case len(buttons) == 0:
		c.Content = []gg.View{s.Icon(icon, 18, fg), Column(inner, 2, texts...)}
	case tight:
		c.VAlign = gg.VAlignTop
		c.Content = []gg.View{s.Icon(icon, 18, fg), Column(inner, 8, append(texts, Row(0, 8, buttons...))...)}
	default:
		c.Content = append([]gg.View{s.Icon(icon, 18, fg), Column(inner, 2, texts...), Gap()}, buttons...)
	}
	return gg.Row(c)
}

// Empty fills a place that has nothing to show yet: a picture, what would be
// here, and how to get it.
func (s *Stage) Empty(width float32, picture gg.View, title, text string, buttons ...gg.View) gg.View {
	views := []gg.View{picture, s.Centered(title, s.Colors.Text, 17, true, min(width, 520))}
	if text != "" {
		views = append(views, s.Centered(text, s.Muted, SizeText, false, min(width, 460)))
	}
	if len(buttons) > 0 {
		views = append(views, gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(8, 0, 0, 0), Spacing: gg.SpacingPx(8), Content: buttons})))
	}
	return gg.Column(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFill, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(8), Padding: gg.PadVH(24, 0), Content: views}))
}

// Outset is a view that reaches past both ends of width by by, such as rows
// whose text is in line with what is above them. The view itself is 2*by
// wider than width.
func Outset(width, by float32, v gg.View) gg.View {
	return gg.Column(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Padding: gg.NewPadding(0, -by, 0, -by), Content: []gg.View{v}}))
}

// RowButton is a whole row one can click, such as an entry of a list.
// Views are laid out in it; selected rows have a stripe at the left end.
func (s *Stage) RowButton(id, label string, width, minHeight float32, selected bool, do func(*gg.Window), views ...gg.View) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		c := Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnEnter: true, ClickOnSpace: true, A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: label}, Width: width, MinHeight: minHeight, Sizing: gg.FixedFit,
			Radius: gg.RadiusPx(6), Padding: gg.PadVH(8, 8), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover}, OnClick: func(ctx gg.EventCtx) { do(ctx.Window); ctx.Consume() }, Content: views})
		if selected {
			c.Color, c.Hover, c.A11YState = s.Selected, gg.HoverStyle{}, gg.AccessStateSelected
		}
		if Focused(w, w.EffID(id)) {
			c.SizeBorder, c.ColorBorder = gg.BorderPx(2), s.Accent
			c.Padding = gg.PadVH(6, 6)
		}
		return gg.Row(c)
	})
}
