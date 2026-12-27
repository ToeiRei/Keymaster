// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws shared parts of pages such as tones, badges, tags, banners,
// empty states and rows.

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

// Edged gives c the hairline a button has, in a hint of fg, the color of what is
// on it.
func Edged(c gg.ContainerCfg, fg gg.Color) gg.ContainerCfg {
	// the content keeps its room
	p := &c.Padding
	p.Top, p.Right, p.Bottom, p.Left = max(0, p.Top-.5), max(0, p.Right-.5), max(0, p.Bottom-.5), max(0, p.Left-.5)
	c.SizeBorder, c.ColorBorder = gg.BorderPx(.5), gg.RGBA(fg.R, fg.G, fg.B, edgeShare)
	return c
}

// edgeShare is how much of the color an edge has, of 255.
const edgeShare = 40

// Badge is a short state, such as "current", in a tone.
func (s *Stage) Badge(text string, t Tone) gg.View {
	fg, area := s.Tone(t)
	return s.badge(text, fg, area)
}

func (s *Stage) badge(text string, fg, area gg.Color) gg.View {
	return gg.Row(Edged(Bare(gg.ContainerCfg{Height: 22, Sizing: gg.FitFixed, Color: area, Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, 8), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(text, fg, SizeSmall, true)}}), fg))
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
func (s *Stage) Tag(t Tag) gg.View { return s.tag(t, tagMost) }

// tag is [Stage.Tag] no wider than most.
func (s *Stage) tag(t Tag, most float32) gg.View {
	c := t.Color
	if c == (gg.Color{}) {
		c = s.Control
	}
	return gg.Row(Edged(Bare(gg.ContainerCfg{Height: tagHeight, Sizing: gg.FitFixed, Color: s.Soft, Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, 8), Spacing: gg.SpacingPx(6), VAlign: gg.VAlignMiddle,
		Content: []gg.View{Dot(c), s.Text(s.Short(t.Text, SizeSmall, false, most-30), s.Colors.Text, SizeSmall, false)}}), c))
}

// TagToggle is a [Stage.Tag] that turns on and off with a click or Space.
func (s *Stage) TagToggle(id string, t Tag, on bool, toggle func(*gg.Window)) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		hue := t.Color
		if hue == (gg.Color{}) {
			hue = s.Control
		}
		c := gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, A11YRole: gg.AccessRoleCheckbox, A11YCfg: gg.A11YCfg{A11YLabel: t.Text}, Height: 28, Sizing: gg.FitFixed,
			Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(ButtonRadius), Padding: gg.PadVH(0, 9), Spacing: gg.SpacingPx(7), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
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
			s.Ring(&c)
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
			s.Ring(&c)
		}
		return gg.Row(c)
	})
	if named {
		return view
	}
	return s.Hint(id+"_tip", name, view)
}

// Tags is as many of tags as fit a line of width, and "+n" with the others
// in a tooltip, drawn as they would be in the line. id is that of the "+n".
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
	views := make([]gg.View, 0, n+2)
	for _, t := range tags[:n] {
		views = append(views, s.Tag(t))
	}
	from := n
	if room := width - more - tagGap; n == 0 && room >= 60 {
		// a number alone says nothing; the tooltip has the name in full
		views = append(views, s.tag(tags[0], room))
		n = 1
	}
	if from < len(tags) {
		rest := make([]string, 0, len(tags)-from)
		for _, t := range tags[from:] {
			rest = append(rest, t.Text)
		}
		count := "…"
		if n < len(tags) {
			count = "+" + strconv.Itoa(len(tags)-n)
		}
		views = append(views, s.hintView(id, strings.Join(rest, ", "), s.moreTags(tags[from:]),
			gg.Row(Edged(Bare(gg.ContainerCfg{Height: tagHeight, Sizing: gg.FitFixed, Color: s.Soft, Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, 8), VAlign: gg.VAlignMiddle,
				Content: []gg.View{s.Text(count, s.Colors.Text, SizeSmall, false)}}), s.Control))))
	}
	return Row(0, tagGap, views...)
}

// moreTags is the inside of the tooltip of [Stage.Tags]: no wider than its
// longest line, and with a number for what would be too much to read.
func (s *Stage) moreTags(tags []Tag) gg.View {
	const widest, most, gap = 264, 20, 6
	over := 0
	if len(tags) > most {
		tags, over = tags[:most-1], len(tags)-most+1
	}
	views := make([]gg.View, 0, len(tags)+1)
	width, line := float32(0), float32(0)
	add := func(v gg.View, need float32) {
		if line > 0 && line+gap+need > widest {
			line = 0
		}
		if line > 0 {
			line += gap
		}
		line += need
		width = max(width, line)
		views = append(views, v)
	}
	for _, t := range tags {
		need := s.TextWidth(t.Text, SizeSmall, false) + 8 + 6 + 16
		if need <= widest {
			add(s.tag(t, need+1), need)
			continue
		}
		c := t.Color
		if c == (gg.Color{}) {
			c = s.Control
		}
		add(gg.Row(Edged(Bare(gg.ContainerCfg{Width: widest, Sizing: gg.FixedFit, Color: s.Soft, Radius: gg.RadiusPx(6), Padding: gg.PadVH(3, 8), Spacing: gg.SpacingPx(6), VAlign: gg.VAlignMiddle,
			Content: []gg.View{Dot(c), s.Paragraph(t.Text, s.Colors.Text, SizeSmall, false, widest-30)}}), c)), widest)
	}
	if over > 0 {
		text := "+" + strconv.Itoa(over)
		add(s.Text(text, s.Muted, SizeSmall, false), s.TextWidth(text, SizeSmall, false))
	}
	return Flow(width+1, gap, views...)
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

// Section is the heading of a part of a page.
func (s *Stage) Section(title string) gg.View { return s.Text(title, s.Colors.Text, 17, true) }

// Banner tells something about the whole page: a title, a text and buttons,
// which may be left out. Only its symbol has the color of the tone, so that it
// is seen but does not outshine the page.
func (s *Stage) Banner(width float32, t Tone, icon, title, text string, buttons ...gg.View) gg.View {
	return gg.Row(s.note(width, Note{Tone: t, Icon: icon, Title: title, Said: Said{Text: text}, Buttons: buttons}, 0))
}

const (
	noteTile, notePad = 32, 12
	// noteTight is the width below which the buttons are under the text
	noteTight = 560
)

// noteRoom is the width of the text of a banner, spare less beside its
// buttons, and whether its title is bold.
func noteRoom(width float32, n Note, spare float32) (inner float32, bold bool) {
	inner = width - 2*Pad - noteTile - 12
	if len(n.Buttons) > 0 && width >= noteTight {
		inner -= 220 + spare
	}
	return inner, n.Text != "" || len(n.Buttons) > 0
}

// note is the banner of n.
func (s *Stage) note(width float32, n Note, spare float32) gg.ContainerCfg {
	t, icon, title, said, buttons := n.Tone, n.Icon, n.Title, n.Said, n.Buttons
	const tile = noteTile
	fg, area := s.Tone(t)
	if t == ToneNone {
		fg, area = s.Accent, s.Selected
	}
	inner, bold := noteRoom(width, n, spare)
	tight := width < noteTight
	texts := []gg.View{s.Paragraph(title, s.Colors.Text, SizeText, bold, inner)}
	if said.Text != "" {
		texts = append(texts, s.Say(said, s.Muted, SizeSmall, inner))
	}
	c := s.Card(width)
	c.Padding, c.Spacing, c.VAlign, c.A11YRole, c.A11YCfg = gg.PadVH(notePad, Pad), gg.SpacingPx(12), gg.VAlignMiddle, gg.AccessRoleGroup, gg.A11YCfg{A11YLabel: title}
	mark := s.Tile(icon, tile, fg, area)
	switch {
	case len(buttons) == 0:
		c.Content = []gg.View{mark, Column(inner, 2, texts...)}
	case tight:
		c.VAlign = gg.VAlignTop
		c.Content = []gg.View{mark, Column(inner, 10, Column(inner, 2, texts...), Row(0, 8, buttons...))}
	default:
		c.Content = append([]gg.View{mark, Column(inner, 2, texts...), Gap()}, buttons...)
	}
	return c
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
	return s.rowButton(id, label, selected, do, Bare(gg.ContainerCfg{Width: width, MinHeight: minHeight, Sizing: gg.FixedFit,
		Radius: gg.RadiusPx(6), Padding: gg.PadVH(8, 8), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: views}))
}

// Choosable is a small card one can click, one of several side by side; the
// selected one has the color of a selection.
func (s *Stage) Choosable(id, label string, width, height float32, selected bool, do func(*gg.Window), views ...gg.View) gg.View {
	return s.rowButton(id, label, selected, do, Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5),
		Radius: gg.RadiusPx(FieldRadius), Padding: gg.PadVH(0, 12), Spacing: gg.SpacingPx(10), VAlign: gg.VAlignMiddle, Content: views}))
}

func (s *Stage) rowButton(id, label string, selected bool, do func(*gg.Window), c gg.ContainerCfg) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		c := c
		c.ID, c.Focusable, c.ClickOnEnter, c.ClickOnSpace, c.A11YRole, c.A11YCfg = id, true, true, true, gg.AccessRoleButton, gg.A11YCfg{A11YLabel: label}
		c.Hover, c.OnClick = gg.HoverStyle{Color: s.Hover}, func(ctx gg.EventCtx) { do(ctx.Window); ctx.Consume() }
		if selected {
			c.Color, c.Hover, c.A11YState = s.Selected, gg.HoverStyle{}, gg.AccessStateSelected
		}
		if Focused(w, w.EffID(id)) {
			s.Ring(&c)
		}
		return gg.Row(c)
	})
}
