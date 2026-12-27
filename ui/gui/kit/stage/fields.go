// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws form fields such as text and date inputs, checkboxes,
// switches and choice cards.

package stage

import (
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// field is the frame of a control one types or chooses in.
func (s *Stage) field(focused, hovered, bad, disabled bool) gg.ContainerCfg {
	c := gg.ContainerCfg{Height: controlHeight, Sizing: gg.FillFixed, Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(FieldRadius), Shadow: s.lift(),
		Padding: gg.PadVH(0, 10), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle}
	if hovered {
		c.ColorBorder = s.Field
	}
	if disabled {
		c.Color, c.ColorBorder, c.Shadow = s.Soft, s.Colors.Line, nil
	}
	edge := s.Accent
	if bad {
		edge = s.Bad
		c.ColorBorder, c.SizeBorder = edge, gg.BorderPx(1)
	}
	if focused {
		c.ColorBorder, c.SizeBorder, c.Shadow = edge, gg.BorderPx(ringWidth), nil
	}
	return c
}

// thick takes the wider border of the focus from the padding, so the
// content stays where it is.
func thick(c gg.ContainerCfg) gg.ContainerCfg {
	more := c.SizeBorder.Or(0) - .5
	p := c.Padding
	c.Padding = gg.NewPadding(max(0, p.Top-more), max(0, p.Right-more), max(0, p.Bottom-more), max(0, p.Left-more))
	return c
}

// Input is a field to type in.
type Input struct {
	ID, Value, Placeholder string
	// Label names it for a screen reader.
	Label string
	Icon  string
	// Width 0 takes the room there is; Height is for Multiline.
	Width, Height float32
	// Masked hides the value behind dots, with a button to show it.
	Masked, Multiline, ReadOnly bool
	// Mono is for keys and addresses.
	Mono bool
	Bad  bool
	// Clear has a button that empties the field.
	Clear bool
	// Copy has a button that copies the value; it names the button.
	Copy string
	// Hidden masks the value for good: nothing shows it.
	Hidden bool
	Change func(w *gg.Window, value string)
	Enter  func(*gg.Window)
	// Escape runs on Esc.
	Escape func(*gg.Window)
	// Date has a calendar; the value is written 2006-01-02, and a time
	// after it stays. Quick are buttons under it, their values dates.
	Date  bool
	Quick []Option
}

// shownSecrets are the masked fields that show their value.
const shownSecrets = "stage.shown"

// HideSecrets masks every masked field again. Whatever opens in front of the
// user calls it, or a secret would be read off the next time its field shows.
func HideSecrets(w *gg.Window) {
	if m := gg.StateMapRead[string, bool](w, shownSecrets); m != nil {
		m.Clear()
	}
}

// plain is the input without a frame.
func (s *Stage) plain(in Input) gg.InputCfg {
	tr, fg := gg.ColorTransparent, s.Colors.Text
	if in.ReadOnly {
		fg = s.Muted
	}
	st := style(fg, SizeText, false)
	if in.Mono {
		st.Family, st.Size = gg.CurrentTheme().Cfg.MonoFontFamily, SizeSmall
	}
	hint := st
	hint.Color = s.Muted
	c := gg.InputCfg{ID: in.ID, Text: in.Value, Placeholder: in.Placeholder, TextStyle: st, PlaceholderStyle: hint, Sizing: gg.FillFit, Padding: gg.NoPadding, SizeBorder: gg.NoBorder, NoMinWidthFloor: true,
		ReadOnly: in.ReadOnly, Colors: gg.ColorSet{Base: tr, Hover: tr, Focus: tr, Click: tr, Border: tr, BorderFocus: tr}, A11YCfg: gg.A11YCfg{A11YLabel: first(in.Label, in.Placeholder)},
		OnTextChanged: func(v string, ctx gg.EventCtx) {
			if in.Change != nil {
				in.Change(ctx.Window, v)
			}
		}}
	if in.Enter != nil {
		c.OnEnter = func(ctx gg.EventCtx) { in.Enter(ctx.Window); ctx.Consume() }
	}
	if in.Escape != nil {
		c.OnKeyDown = func(ctx gg.EventCtx) {
			if ctx.Event.KeyCode == gg.KeyEscape {
				in.Escape(ctx.Window)
				ctx.Consume()
			}
		}
	}
	return c
}

// centered moves an input down like [Stage.Text], so it lines up with it.
func (s *Stage) centered(v gg.View) gg.View {
	return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NewPadding(max(0, s.above(style(s.Muted, SizeText, false))), 0, 0, 0), Content: []gg.View{v}}))
}

// Tool is a small button inside a field or row; label is its tooltip. The
// keyboard does without it.
func (s *Stage) Tool(id, icon, label string, do func(*gg.Window)) gg.View {
	return s.tool(id, icon, label, func(ctx gg.EventCtx) { do(ctx.Window) })
}

// toolSize is the width and height of a [Stage.Tool].
const toolSize = 24

// MoreTool is the button with the dots at the end of a row, which opens its
// menu; open gets where the button is. It takes clicks in all of its place,
// width wide and as high as the row, so nobody has to aim at the dots. The
// button keeps the look of being pointed at while the menu is open.
func (s *Stage) MoreTool(id string, width float32, open func(*gg.Window, Spot)) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		path := w.EffID(id)
		opens(w, path)
		c := Bare(gg.ContainerCfg{ID: id, Width: width, Sizing: gg.FixedFill, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, OnHover: keepHover, A11YRole: gg.AccessRoleButton,
			OnClick: func(ctx gg.EventCtx) {
				open(ctx.Window, SpotOf(ctx).Middle(toolSize))
				if m := gg.StateMapRead[string, *popup](ctx.Window, popups); m != nil {
					if o, ok := m.Get(popups); ok {
						o.from = path
					}
				}
				ctx.Consume()
			}})
		lit := near(w, path)
		if openFrom(w, path) != nil {
			lit, c.A11YState = 1, gg.AccessStateExpanded
		}
		// its dots are as wide as the line
		dots := s.icon(IconMore, controlIcon, 3, Toward(s.Muted, s.Colors.Text, lit))
		c.Content = []gg.View{gg.Row(Bare(gg.ContainerCfg{Width: toolSize, Height: toolSize, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(ItemRadius), Color: Faint(s.Colors.Text, lit*moreShare/255),
			HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: []gg.View{dots}}))}
		return gg.Row(c)
	})
}

// toolShare is how much of the color of the text is on a tool that is pointed
// at, of 255: it shows on any ground, such as a selected row.
const toolShare = 24

// moreShare is the same for [Stage.MoreTool]. It is alone at the end of a row
// that loses its own color then, so it has to show by itself.
const moreShare = 40

// tool draws a [Stage.Tool]. What it is in, such as a row, does not look
// pointed at while the pointer is on the tool.
func (s *Stage) tool(id, icon, label string, do func(gg.EventCtx)) gg.View {
	hover := Faint(s.Colors.Text, toolShare/255.)
	c := Bare(gg.ContainerCfg{ID: id, Width: toolSize, Height: toolSize, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(ItemRadius), Hover: gg.HoverStyle{Color: hover}, OnHover: keepHover, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
		A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: label}, OnClick: func(ctx gg.EventCtx) { do(ctx); ctx.Consume() }})
	c.Content = []gg.View{s.icon(icon, controlIcon, 1.6, s.Muted)}
	view := Glow(c)
	if label == "" {
		return view
	}
	return s.Hint(id+"_tip", label, view)
}

// Input draws in. The field's tools have its ID with "_clear", "_show",
// "_copy" and "_calendar".
func (s *Stage) Input(in Input) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		path := w.EffID(in.ID)
		if w.IsFocus(path) {
			gg.StateMap[string, string](w, typing, 1).Set(typing, path)
		}
		var pop *popup
		if in.Date {
			pop = openAt(w, path)
		}
		c := s.field(w.IsFocus(path) || pop != nil, w.IsHovered(path), in.Bad, in.ReadOnly)
		cfg := s.plain(in)
		var before, after []gg.View
		if in.Date && in.Icon == "" {
			in.Icon = IconDate
		}
		if in.Icon != "" {
			before = append(before, s.Icon(in.Icon, 16, s.Muted))
		}
		if in.Clear && in.Value != "" {
			after = append(after, s.Tool(in.ID+"_clear", IconCross, "×", func(w *gg.Window) { in.Change(w, ""); w.SetFocus(path) }))
		}
		if in.Masked {
			shown, _ := gg.StateMap[string, bool](w, shownSecrets, 16).Get(path)
			cfg.IsPassword = !shown
			icon := IconEye
			if shown {
				icon = IconHidden
			}
			after = append(after, s.Tool(in.ID+"_show", icon, "•••", func(w *gg.Window) { gg.StateMap[string, bool](w, shownSecrets, 16).Set(path, !shown) }))
		}
		if in.Hidden {
			cfg.IsPassword = true
		}
		if in.Copy != "" {
			after = append(after, s.Tool(in.ID+"_copy", IconCopy, in.Copy, func(w *gg.Window) { w.SetClipboard(in.Value) }))
		}
		if in.Date {
			cfg.OnKeyDown = in.dateKeys(path)
			after = append(after, s.Tool(in.ID+"_calendar", IconDown, in.Label, func(w *gg.Window) { in.toggleCalendar(w, path) }))
		}
		if in.Multiline {
			// dots need no more than a line
			cfg.Mode, cfg.Sizing, cfg.Scrollable = gg.InputMultiline, gg.FillFill, !in.Hidden
			c.Height, c.VAlign, c.Padding = first32(in.Height, 84), gg.VAlignTop, gg.PadVH(8, 10)
			if in.Hidden {
				c.Height, c.Clip = controlHeight, true
			}
			c.Content = append(append(before, gg.Input(cfg)), after...)
		} else {
			if len(after) > 0 {
				c.Padding = gg.NewPadding(0, 4, 0, 10)
			}
			c.Content = append(append(before, s.centered(gg.Input(cfg))), after...)
		}
		if len(after) > 1 {
			c.Spacing = gg.SpacingPx(4)
		}
		if in.Width > 0 {
			c.Width, c.Sizing = in.Width, gg.FixedFixed
		}
		if cfg.IsPassword {
			c.AmendLayout = func(ctx gg.EventCtx) { unread(ctx.Layout) }
		}
		if pop != nil {
			c.Content = append(c.Content, shield(w, path), s.calendar(in, pop, path))
		}
		return gg.Row(thick(c))
	})
}

// unread keeps the texts in l from screen readers: they would get the text of a
// masked field, not its dots. The field itself still has its label.
func unread(l *gg.Layout) {
	if l.Shape != nil && l.Shape.TC != nil {
		l.Shape.A11YRole = gg.AccessRoleNone
	}
	for i := range l.Children {
		unread(&l.Children[i])
	}
}

// Boxed is a frame like that of a field around parts that are only shown, one
// under the other from edge to edge.
func (s *Stage) Boxed(width float32, views ...gg.View) gg.View {
	c := s.field(false, false, false, false)
	c.Width, c.Height, c.Sizing, c.Shadow = width, 0, gg.FixedFit, nil
	c.Padding, c.Spacing, c.Content = gg.NoPadding, gg.NoSpacing, views
	return gg.Column(c)
}

func first32(a, b float32) float32 {
	if a != 0 {
		return a
	}
	return b
}

const dayLayout = "2006-01-02"

// day is the date in Value, false if there is none.
func (in Input) day() (time.Time, bool) {
	if len(in.Value) < len(dayLayout) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(dayLayout, in.Value[:len(dayLayout)], time.Local)
	return t, err == nil
}

// setDay writes d and keeps the time after it.
func (in Input) setDay(w *gg.Window, d time.Time) {
	rest := ""
	if _, ok := in.day(); ok {
		rest = in.Value[len(dayLayout):]
	}
	in.Change(w, d.Format(dayLayout)+rest)
}

func monthOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local)
}

func (in Input) toggleCalendar(w *gg.Window, path string) {
	if openAt(w, path) != nil {
		ClosePopups(w)
		return
	}
	d, ok := in.day()
	if !ok {
		d = time.Now()
	}
	openPopup(w, popup{path: path, month: monthOf(d)})
}

// dateKeys opens the calendar and moves the day in it.
func (in Input) dateKeys(path string) func(gg.EventCtx) {
	return func(ctx gg.EventCtx) {
		w, k := ctx.Window, ctx.Event.KeyCode
		o := openAt(w, path)
		switch {
		case k == gg.KeyEscape && o != nil:
			ClosePopups(w)
		case k == gg.KeyEscape && in.Escape != nil:
			in.Escape(w)
		case k == gg.KeyDown && o == nil:
			in.toggleCalendar(w, path)
		case (k == gg.KeyDown || k == gg.KeyUp) && o != nil:
			d, ok := in.day()
			switch {
			case !ok:
				d = time.Now()
			case k == gg.KeyDown:
				d = d.AddDate(0, 0, 1)
			default:
				d = d.AddDate(0, 0, -1)
			}
			o.month = monthOf(d)
			in.setDay(w, d)
		default:
			return
		}
		ctx.Consume()
	}
}

// DayID is the ID of the day d in an open calendar.
func DayID(d time.Time) string { return "day_" + d.Format(dayLayout) }

// calendar is a month to pick a day from.
func (s *Stage) calendar(in Input, o *popup, path string) gg.View {
	const cell, width = dayCell, monthWidth + 16
	loc := gg.CurrentLocale()
	month := o.month
	turn := func(d int) func(*gg.Window) { return func(*gg.Window) { o.month = month.AddDate(0, d, 0) } }
	views := []gg.View{gg.Row(Bare(gg.ContainerCfg{Height: 32, Sizing: gg.FillFixed, Padding: gg.NewPadding(0, 4, 0, 10), VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(4),
		Content: []gg.View{s.Text(loc.MonthsFull[month.Month()-1]+" "+strconv.Itoa(month.Year()), s.Colors.Text, SizeText, true), Gap(),
			s.Tool("month_before", IconLeft, "‹", turn(-1)), s.Tool("month_after", IconRight, "›", turn(1))}}))}
	views = append(views, s.weekdays())
	picked, has := in.day()
	now := time.Now()
	d := weekStart(month)
	for range 6 {
		row := make([]gg.View, 7)
		for i := range row {
			day := d
			on := has && day.Equal(picked)
			fg := s.Colors.Text
			c := Bare(gg.ContainerCfg{ID: DayID(day), Width: 32, Height: 32, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(6), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Soft},
				A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: day.Format(dayLayout)}, OnClick: func(ctx gg.EventCtx) {
					ClosePopups(ctx.Window)
					in.setDay(ctx.Window, day)
					ctx.Window.SetFocus(path)
					ctx.Consume()
				}})
			switch {
			case on:
				fg, c.Color, c.Hover = white, s.Fill, gg.HoverStyle{}
			case day.Year() == now.Year() && day.YearDay() == now.YearDay():
				fg, c.ColorBorder, c.SizeBorder = s.Accent, s.Accent, gg.BorderPx(1)
			case day.Month() != month.Month():
				fg = s.Control
			}
			c.Content = []gg.View{s.Text(strconv.Itoa(day.Day()), fg, SizeText, on)}
			row[i] = Cell(cell, gg.Row(c))
			d = d.AddDate(0, 0, 1)
		}
		views = append(views, Row(0, 0, row...))
	}
	if len(in.Quick) > 0 {
		quick := make([]gg.View, len(in.Quick))
		for i, q := range in.Quick {
			quick[i] = gg.Row(Bare(gg.ContainerCfg{ID: QuickID(i), Height: 28, Sizing: gg.FillFixed, Radius: gg.RadiusPx(6), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
				OnClick: func(ctx gg.EventCtx) {
					ClosePopups(ctx.Window)
					in.Change(ctx.Window, q.Value)
					ctx.Consume()
				}, Content: []gg.View{s.Text(q.Label, s.Accent, SizeSmall, true)}}))
		}
		views = append(views, gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NewPadding(4, -8, 4, -8), Content: []gg.View{s.Line()}})), gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFit, Content: quick})))
	}
	return gg.Column(s.sheet(width, 8, views...))
}

// Labelled puts label above control and, below it, what is wrong, or else a
// hint. An empty label is left out; width is the control's.
func (s *Stage) Labelled(label string, control gg.View, hint, wrong string, width float32) gg.View {
	var views []gg.View
	if label != "" {
		views = append(views, s.Paragraph(label, s.Colors.Text, SizeText, true, width))
	}
	views = append(views, control)
	switch {
	case wrong != "":
		views = append(views, gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Spacing: gg.SpacingPx(6), Content: []gg.View{s.Icon(IconWarn, 16, s.Bad), s.Paragraph(wrong, s.Bad, SizeSmall, false, width-22)}})))
	case hint != "":
		views = append(views, s.Paragraph(hint, s.Muted, SizeSmall, false, width))
	}
	return Column(width, 6, views...)
}

// choice is the area one clicks for a checkbox or radio with its texts.
func (s *Stage) choice(id, label string, on bool, role gg.AccessRole, do func(*gg.Window), mark gg.View, views ...gg.View) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		c := Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, A11YRole: role, A11YCfg: gg.A11YCfg{A11YLabel: label}, Sizing: gg.FitFit, Padding: gg.PadVH(4, 6), Radius: gg.RadiusPx(6), Spacing: gg.SpacingPx(8),
			Hover: gg.HoverStyle{Color: s.Hover}, OnClick: func(ctx gg.EventCtx) { do(ctx.Window); ctx.Consume() }, Content: append([]gg.View{mark}, views...)})
		if on {
			c.A11YState = gg.AccessStateChecked
		}
		if Focused(w, w.EffID(id)) {
			s.Ring(&c)
		}
		return gg.Row(c)
	})
}

// Check is a checkbox with a label and, below it, a hint.
func (s *Stage) Check(id, label, hint string, on bool, width float32, toggle func(*gg.Window)) gg.View {
	inner := width - 12 - 24
	texts := []gg.View{s.Paragraph(label, s.Colors.Text, SizeText, false, inner)}
	if hint != "" {
		texts = append(texts, s.Paragraph(hint, s.Muted, SizeSmall, false, inner))
	}
	box := gg.Row(Bare(gg.ContainerCfg{Padding: gg.NewPadding(1, 0, 0, 0), Sizing: gg.FitFit, Content: []gg.View{s.box(on)}}))
	return s.choice(id, label, on, gg.AccessRoleCheckbox, toggle, box, Column(inner, 2, texts...))
}

// Switch turns something on or off at once, with a label and a hint at the
// left end.
func (s *Stage) Switch(id, label, hint string, on bool, width float32, toggle func(*gg.Window)) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		track, left := s.Control, float32(2)
		if on {
			track, left = s.Fill, 18
		}
		knob := gg.Row(Bare(gg.ContainerCfg{Width: 16, Height: 16, Sizing: gg.FixedFixed, Color: white, Radius: gg.RadiusPx(8), Shadow: s.lift()}))
		c := Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, A11YRole: gg.AccessRoleCheckbox, A11YCfg: gg.A11YCfg{A11YLabel: label}, Width: 36, Height: 20, Sizing: gg.FixedFixed, Color: track, Radius: gg.RadiusPx(10),
			Padding: gg.NewPadding(2, 2, 2, left), OnClick: func(ctx gg.EventCtx) { toggle(ctx.Window); ctx.Consume() }, Content: []gg.View{knob}})
		if on {
			c.A11YState = gg.AccessStateChecked
		}
		if Focused(w, w.EffID(id)) {
			edge := s.Accent
			if on {
				edge = s.Colors.Text
			}
			s.edge(&c, ringWidth, edge)
		}
		inner := width - 36 - 16
		texts := []gg.View{s.Paragraph(label, s.Colors.Text, SizeText, true, inner)}
		if hint != "" {
			texts = append(texts, s.Paragraph(hint, s.Muted, SizeSmall, false, inner))
		}
		return Row(width, 16, Column(inner, 2, texts...), gg.Row(c))
	})
}

// ChoiceID is the ID of the card for value of the [Stage.Choices] id.
func ChoiceID(id, value string) string { return id + "_" + strings.ReplaceAll(value, ":", "_") }

// Choices are cards to pick one from, for a choice that needs explaining:
// label, hint and icon of each are in sight. They stand in columns.
func (s *Stage) Choices(id string, options []Option, value string, width float32, columns int, pick func(*gg.Window, string)) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		const gap = 8
		n := max(1, columns)
		each := (width - gap*float32(n-1)) / float32(n)
		inner := each - 24 - 16 - 12
		if len(options) > 0 && options[0].Icon != "" {
			inner -= 18 + 12
		}
		tall := float32(40)
		for _, o := range options {
			lines := len(s.Lines(o.Label, SizeText, true, inner))
			if o.Hint != "" {
				lines += len(s.Lines(o.Hint, SizeSmall, false, inner))
			}
			tall = max(tall, float32(lines)*20+24)
		}
		var rows, row []gg.View
		for i, o := range options {
			on := o.Value == value
			dot := gg.ContainerCfg{Width: 16, Height: 16, Sizing: gg.FixedFixed, Color: s.Colors.Card, ColorBorder: s.Field, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(8), Padding: gg.NoPadding, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle}
			c := gg.ContainerCfg{ID: ChoiceID(id, o.Value), Focusable: true, ClickOnSpace: true, A11YRole: gg.AccessRoleRadioButton, A11YCfg: gg.A11YCfg{A11YLabel: o.Label, A11YDescription: o.Hint}, Width: each, Height: tall, Sizing: gg.FixedFixed,
				Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(FieldRadius), Shadow: s.lift(), Padding: gg.PadVH(0, 12), Spacing: gg.SpacingPx(12), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
				OnClick: func(ctx gg.EventCtx) { pick(ctx.Window, o.Value); ctx.Consume() }}
			icon := s.Muted
			if on {
				icon = s.Accent
				c.Color, c.ColorBorder, c.Hover, c.A11YState = s.Selected, s.Accent, gg.HoverStyle{}, gg.AccessStateChecked
				dot.Color, dot.ColorBorder = s.Fill, s.Fill
				dot.Content = []gg.View{gg.Row(Bare(gg.ContainerCfg{Width: 6, Height: 6, Sizing: gg.FixedFixed, Color: white, Radius: gg.RadiusPx(3)}))}
			}
			if Focused(w, w.EffID(c.ID)) {
				s.Ring(&c)
			}
			texts := []gg.View{s.Paragraph(o.Label, s.Colors.Text, SizeText, true, inner)}
			if o.Hint != "" {
				texts = append(texts, s.Paragraph(o.Hint, s.Muted, SizeSmall, false, inner))
			}
			c.Content = []gg.View{gg.Row(dot)}
			if o.Icon != "" {
				c.Content = append(c.Content, s.Icon(o.Icon, 18, icon))
			}
			c.Content = append(c.Content, Column(inner, 2, texts...))
			row = append(row, gg.Row(c))
			if len(row) == n || i == len(options)-1 {
				rows, row = append(rows, Row(0, gap, row...)), nil
			}
		}
		return Column(width, gap, rows...)
	})
}
