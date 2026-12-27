// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage

import (
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
)

// HeadingID is the heading of a page; focus it after a step, so a screen
// reader tells where one is.
const HeadingID = "stage_heading"

// Steps shows the steps of a task: done ones ticked, the current one named.
// current is len(names) once all are done.
func (s *Stage) Steps(names []string, current int) gg.View {
	var views []gg.View
	for i, name := range names {
		if i > 0 {
			c, wide := s.Colors.Line, float32(40)
			if current >= i {
				c = s.Mark
			}
			if s.Narrow() {
				wide = 12
			}
			views = append(views, gg.Row(Bare(gg.ContainerCfg{Width: wide, Height: 2, Sizing: gg.FixedFixed, Color: c, Radius: gg.RadiusPx(1)})))
		}
		circle := gg.ContainerCfg{Width: 24, Height: 24, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(12), Color: gg.ColorTransparent, ColorBorder: s.Control, SizeBorder: gg.BorderPx(.5), Padding: gg.NoPadding, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle}
		number := s.Muted
		if i <= current {
			circle.Color, circle.ColorBorder, number = s.Fill, s.Fill, white
		}
		circle.Content = []gg.View{s.Text(strconv.Itoa(i+1), number, SizeSmall, true)}
		if i < current {
			circle.Content = []gg.View{s.icon(IconCheck, 12, 3, white)}
		}
		step := []gg.View{gg.Row(circle)}
		if s.Width >= 760 {
			c := s.Muted
			if i == current {
				c = s.Colors.Text
			}
			step = append(step, s.Text(name, c, SizeText, i == current))
		}
		views = append(views, Row(0, 8, step...))
	}
	return Row(0, 8, views...)
}

// HeadHeight is the height of a [Stage.Frame]'s head, Margin what it and the
// pages leave free at the sides.
const (
	HeadHeight = 64
	Margin     = 24
)

// Heading is a picture over a title and a sentence, centered.
func (s *Stage) Heading(width float32, picture gg.View, title, text string) gg.View {
	lines := []gg.View{s.Centered(title, s.Colors.Text, SizeTitle, true, width)}
	if text != "" {
		lines = append(lines, s.Centered(text, s.Muted, SizeText, false, min(width, 460)))
	}
	head := gg.Column(Bare(gg.ContainerCfg{ID: HeadingID, Focusable: true, A11YRole: gg.AccessRoleHeading, A11YCfg: gg.A11YCfg{A11YLabel: title, A11YDescription: text},
		Sizing: gg.FitFit, HAlign: gg.HAlignCenter, Spacing: gg.SpacingPx(4), Content: lines}))
	return gg.Column(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Spacing: gg.SpacingPx(16), Content: []gg.View{picture, head}}))
}

// Notice is a warning with a way out; text may have several lines.
func (s *Stage) Notice(width float32, icon, title, text string, b Button) gg.View {
	tight := width < 520
	inner := width - 16 - 18 - 12 - 8
	if !tight {
		inner -= s.ButtonWidth(b.Label) + 12
	}
	lines := []gg.View{s.Paragraph(title, s.Warn, SizeText, true, inner)}
	for line := range strings.Lines(text) {
		lines = append(lines, s.Paragraph(strings.TrimSpace(line), s.Warn, SizeSmall, false, inner))
	}
	body := Column(inner, 2, lines...)
	c := Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, Color: s.WarnArea, Radius: gg.RadiusPx(CardRadius), Padding: gg.NewPadding(8, 8, 8, 16), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, A11YRole: gg.AccessRoleGroup,
		Content: []gg.View{s.Icon(icon, 18, s.Warn), body, s.Button(b)}})
	if tight {
		c.VAlign, c.Content = gg.VAlignTop, []gg.View{s.Icon(icon, 18, s.Warn), Column(inner, 8, body, s.Button(b))}
	}
	return gg.Row(c)
}

// Progress is a bar for done of total; label names it.
func (s *Stage) Progress(width float32, label string, done, total int) gg.View {
	bar := Bare(gg.ContainerCfg{Width: width, Height: 8, Sizing: gg.FixedFixed, Color: s.Soft, Radius: gg.RadiusPx(4), A11YRole: gg.AccessRoleProgressBar, A11YCfg: gg.A11YCfg{A11YLabel: label},
		A11YValue: gg.AccessValue{Now: float32(done), Max: float32(total)}})
	if s.Dark {
		bar.Color = rgb(0x2f353e)
	}
	id := "progress:" + label
	if done == 0 {
		Begin(s.W, id)
		return gg.Row(bar)
	}
	if share := Move(s.W, id, float32(done)/float32(max(1, total)), Swift); share > 0 {
		bar.Content = []gg.View{gg.Row(Bare(gg.ContainerCfg{Width: max(8, width*share), Height: 8, Sizing: gg.FixedFixed, Color: s.Mark, Radius: gg.RadiusPx(4)}))}
	}
	return gg.Row(bar)
}

// Code shows lines of a file, each with its sign, without wrapping. The
// signs stay in place while the text scrolls sideways.
func (s *Stage) Code(id, label string, width float32, lines []CodeLine) gg.View {
	const margin, height = 32, 20
	mono := func(c gg.Color) gg.TextStyle {
		t := gg.CurrentTheme().TextStyleDef
		t.Family, t.Size, t.Color = gg.CurrentTheme().Cfg.MonoFontFamily, SizeSmall, c
		return t
	}
	wide := width - margin
	for _, l := range lines {
		wide = max(wide, s.measure(l.Text, mono(s.Muted))+16)
	}
	row := func(width float32, area, fg gg.Color, text string, left float32) gg.View {
		return gg.Row(Bare(gg.ContainerCfg{Width: width, Height: height, Sizing: gg.FixedFixed, Color: area, Radius: gg.NoRadius, Padding: gg.NewPadding(0, 0, 0, left), VAlign: gg.VAlignMiddle,
			Content: []gg.View{gg.Text(gg.TextCfg{Text: text, TextStyle: mono(fg), Mode: gg.TextModeSingleLine})}}))
	}
	signs, texts := make([]gg.View, len(lines)), make([]gg.View, len(lines))
	for i, l := range lines {
		area, fg := gg.ColorTransparent, s.Muted
		switch l.Sign {
		case "−":
			area, fg = s.BadArea, s.Bad
		case "+":
			area, fg = s.GoodArea, s.Good
		}
		signs[i], texts[i] = row(margin, area, fg, l.Sign, 16), row(wide, area, fg, l.Text, 0)
	}
	tall := float32(len(lines))*height + 20
	pad := gg.NewPadding(8, 0, 12, 0)
	return gg.Row(Bare(gg.ContainerCfg{Width: width, Height: tall, Sizing: gg.FixedFixed, Spacing: gg.NoSpacing, Content: []gg.View{
		gg.Column(Bare(gg.ContainerCfg{Width: margin, Height: tall, Sizing: gg.FixedFixed, Padding: pad, Spacing: gg.NoSpacing, Content: signs})),
		gg.Column(Bare(gg.ContainerCfg{ID: id, Focusable: true, Width: width - margin, Height: tall, Sizing: gg.FixedFixed, Scrollable: true, ScrollMode: gg.ScrollHorizontalOnly, ScrollbarCfgX: s.Scrollbar(),
			Padding: pad, Spacing: gg.NoSpacing, Clip: true, A11YCfg: gg.A11YCfg{A11YLabel: label}, Content: texts})),
	}}))
}

// CodeLine is a line of [Stage.Code]; Sign is "+", "−" or a blank.
type CodeLine struct{ Sign, Text string }

// ScrollList makes c scroll at height.
func (s *Stage) ScrollList(c gg.ContainerCfg, id string, height float32) gg.ContainerCfg {
	c.ID, c.Height, c.Sizing, c.Focusable = id, height, gg.FixedFixed, true
	c.Scrollable, c.ScrollMode, c.ScrollbarCfgY = true, gg.ScrollVerticalOnly, s.Scrollbar()
	return c
}

// Below is the height in which a page fades out at the bottom of the window,
// that of the end of the navigation beside it.
const Below = 65

// FadeBelow lies over the last [Below] points of a page and is as wide, as far
// as more of the page's list called id is below: what is cut there fades out,
// together with the pattern beside it.
func (s *Stage) FadeBelow(id string, width float32) gg.View {
	ground := gg.CurrentTheme().ColorBackground
	clear := ground
	clear.A = 0
	c := Bare(gg.ContainerCfg{Width: width, Height: Below, Sizing: gg.FixedFixed, Radius: gg.NoRadius,
		Gradient: &gg.GradientDef{Direction: gg.GradientToBottom, Stops: []gg.GradientStop{{Color: clear, Pos: 0}, {Color: ground, Pos: 1}}}})
	c.AmendLayout = func(ctx gg.EventCtx) {
		ctx.Layout.Shape.Opacity *= max(0, min(1, below(ctx.Layout, id)/Margin))
	}
	return gg.Row(c)
}

// below is how much there is below the end of the list called id, which is
// in the same picture as l and before it. The window only knows how it was in
// the last one, where the list may have been missing or of another size: the
// end of a page would flicker as something moves.
func below(l *gg.Layout, id string) float32 {
	for l.Parent != nil {
		l = l.Parent
	}
	list := listIn(l, id)
	if list == nil {
		return 0
	}
	end := list.Shape.Y
	for i := range list.Children {
		if c := list.Children[i].Shape; c != nil && !c.Float && !c.OverDraw {
			end = max(end, c.Y+c.Height)
		}
	}
	return end - list.Shape.Y - list.Shape.Height
}

// listIn is what scrolls in l and is called id.
func listIn(l *gg.Layout, id string) *gg.Layout {
	if s := l.Shape; s != nil && s.Scrollable && (s.ID == id || strings.HasSuffix(s.ID, gg.IDSep+id)) {
		return l
	}
	for i := range l.Children {
		if found := listIn(&l.Children[i], id); found != nil {
			return found
		}
	}
	return nil
}

// footWidth is the width of what is in a [Stage.Foot]: the same in every
// step, so the buttons stay in place.
const footWidth = 760

// Foot is a bar at the bottom of a [Stage.Frame] that stays while the content
// scrolls: the way back at the left end, the way on at the right end with hint
// beside it. Back may be nil and hint empty.
func (s *Stage) Foot(back gg.View, hint string, next ...gg.View) gg.View {
	width := min(s.Width-2*Margin, footWidth)
	var buttons, above []gg.View
	if back != nil {
		buttons = append(buttons, back)
	}
	buttons = append(buttons, Gap())
	if hint != "" {
		if text := s.Text(hint, s.Muted, SizeSmall, false); width >= 520 {
			buttons = append(buttons, text)
		} else {
			above = append(above, text)
		}
	}
	row := gg.Row(Bare(gg.ContainerCfg{Width: width, MinHeight: controlHeight, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Content: append(buttons, next...)}))
	return gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FillFit, Color: s.Colors.Card, Radius: gg.NoRadius, Spacing: gg.NoSpacing, HAlign: gg.HAlignCenter,
		Content: []gg.View{s.Line(), gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.PadVH(12, 0), Spacing: gg.SpacingPx(8), HAlign: gg.HAlignCenter, Content: append(above, row)}))}}))
}

// Frame is a whole window.
type Frame struct {
	// ID names the scrolling content. Give every step its own, so each
	// starts at its top.
	ID string
	// Title is beside the logo.
	Title string
	Steps []string
	Step  int
	// Close is at the right end of the head; none if its Do is nil.
	Close Button
	// Content is centered, Width wide; it scrolls if it is higher than the
	// window.
	Width, Spacing float32
	Content        []gg.View
	// Fill gives the content the height of the window, for a list in it that
	// takes what the rest leaves: that alone scrolls then.
	Fill bool
	// Foot is a [Stage.Foot] or nil.
	Foot gg.View
	// OnClick gets clicks beside all controls.
	OnClick func(*gg.Window)
}

// lower moves l and all in it down by y.
func lower(l *gg.Layout, y float32) {
	l.Shape.Y += y
	for i := range l.Children {
		lower(&l.Children[i], y)
	}
}

// Frame draws f. What does not fit fades out over the foot.
func (s *Stage) Frame(f Frame) gg.View {
	logo := []gg.View{s.LogoHome("frame_logo", 26, nil)}
	if s.Width >= 760 {
		logo = append(logo, s.Text(f.Title, s.Colors.Text, 15, true))
	}
	var close []gg.View
	if f.Close.Do != nil {
		close = append(close, s.Button(f.Close))
	}
	side := func(align gg.HorizontalAlign, views ...gg.View) gg.View {
		return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFit, HAlign: align, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(8), Content: views}))
	}
	head := gg.Row(Bare(gg.ContainerCfg{Height: HeadHeight, Sizing: gg.FillFixed, Padding: gg.PadVH(0, Margin), Spacing: gg.SpacingPx(16), VAlign: gg.VAlignMiddle,
		Content: []gg.View{side(gg.HAlignLeft, logo...), s.Steps(f.Steps, f.Step), side(gg.HAlignRight, close...)}}))
	// springs center what is lower than the window
	spring := func() gg.View { return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFill})) }
	content := gg.Column(Bare(gg.ContainerCfg{Width: f.Width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Padding: gg.NewPadding(8, 0, 24, 0), Spacing: gg.SpacingPx(f.Spacing), Content: f.Content}))
	inside := []gg.View{spring(), content, spring()}
	if f.Fill {
		inside = []gg.View{gg.Column(Bare(gg.ContainerCfg{Width: f.Width, Sizing: gg.FixedFill, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Padding: gg.NewPadding(8, 0, 24, 0), Spacing: gg.SpacingPx(f.Spacing), Content: f.Content}))}
	}
	list := gg.Column(Bare(gg.ContainerCfg{ID: f.ID, Sizing: gg.FillFill, HAlign: gg.HAlignCenter, Spacing: gg.NoSpacing, Clip: true, Scrollable: true, ScrollMode: gg.ScrollVerticalOnly, ScrollbarCfgY: s.Scrollbar(),
		Content: inside}))
	ww, _ := s.W.WindowSize()
	// takes no room, which a height of 0 would not mean, and lies over the
	// end of the list above it
	fade := gg.Column(Bare(gg.ContainerCfg{Width: float32(ww), Height: .01, Sizing: gg.FixedFixed, Content: []gg.View{s.FadeBelow(f.ID, float32(ww))}, AmendLayout: func(ctx gg.EventCtx) {
		for i := range ctx.Layout.Children {
			lower(&ctx.Layout.Children[i], -Below)
		}
	}}))
	views := []gg.View{head, list, fade}
	if f.Foot != nil {
		views = append(views, f.Foot)
	}
	if name := BackdropOf(s.W); name != "" {
		views = []gg.View{s.Backdrop(name, frameVeil, float32(ww), Under(s.W), gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Content: views})))}
	}
	return gg.Column(Bare(gg.ContainerCfg{Sizing: gg.FillFill, Color: s.Back, Radius: gg.NoRadius, Spacing: gg.NoSpacing, Content: views,
		OnClick: func(ctx gg.EventCtx) {
			if f.OnClick != nil {
				f.OnClick(ctx.Window)
			}
		}}))
}
