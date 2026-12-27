// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the basic controls such as buttons, segments, checkboxes,
// pills and scrollbars.

package stage

import (
	"math"
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Kind is how much a button stands out.
type Kind int

// The kinds of buttons.
const (
	// Plain is any button, Primary the one that goes on.
	Plain Kind = iota
	Primary
	// Quiet is text only until the pointer is on it.
	Quiet
	// Symbol shows only the icon, and the label as a tooltip.
	Symbol
	// Link is text only and as high as text, to lead somewhere.
	Link
)

// Button is a button. A nil Do disables it.
type Button struct {
	ID, Label string
	Kind      Kind
	Icon      string
	Do        func(*gg.Window)
	// OnEscape runs on Esc while the button has the focus.
	OnEscape func(*gg.Window)
	// Expanded is set for a [Symbol] that opened something.
	Expanded bool
	// Busy disables the button and turns a spinner in it.
	Busy bool
	// Danger is for what cannot be undone.
	Danger bool
	// Saves makes [PressSave] press it.
	Saves bool
	// Tip is a tooltip, e.g. for why the button is disabled.
	Tip string
	// Keys is its shortcut, which the tooltip shows.
	Keys string
	// items are the menu of a [Stage.MenuButton]
	items []Item
	// Flush and FlushLeft put the text of a [Link], not its area, in line with
	// what is above and below it at the right or left.
	Flush, FlushLeft bool
}

const controlHeight = 32

// linkPad is the room between the text of a [Link] and the end of its area.
const linkPad = 8

// controlIcon is the size of the icons in buttons and menus.
const controlIcon = 18

// ButtonWidth is the width of a button without an icon.
func (s *Stage) ButtonWidth(label string) float32 {
	return s.TextWidth(label, SizeText, true) + 2*14 + 1
}

// Ring marks c as focused. The mark is inside of c, so nothing around c cuts
// it off; ask [Focused] whether to show it.
func (s *Stage) Ring(c *gg.ContainerCfg) { s.edge(c, ringWidth, s.Accent) }

// ringWidth is the width of the mark of the focus.
const ringWidth = 2

// edge gives c a border and takes what it is wider from the padding, so the
// content stays where it is.
func (s *Stage) edge(c *gg.ContainerCfg, width float32, color gg.Color) {
	more := width - c.SizeBorder.Or(0)
	p := c.Padding
	c.Padding = gg.NewPadding(max(0, p.Top-more), max(0, p.Right-more), max(0, p.Bottom-more), max(0, p.Left-more))
	c.SizeBorder, c.ColorBorder = gg.BorderPx(width), color
}

// lift is the shadow under a button.
func (s *Stage) lift() *gg.BoxShadow {
	return &gg.BoxShadow{Color: s.Lift, OffsetY: 1, BlurRadius: 2}
}

// Button draws b.
func (s *Stage) Button(b Button) gg.View {
	view := gg.ViewFunc(func(w *gg.Window) gg.View {
		fg := s.Colors.Text
		c := gg.ContainerCfg{ID: b.ID, Height: controlHeight, Sizing: gg.FitFixed, Padding: gg.PadVH(0, 14), Spacing: gg.SpacingPx(8),
			Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(ButtonRadius), Shadow: s.lift(), VAlign: gg.VAlignMiddle, HAlign: gg.HAlignCenter,
			Hover: gg.HoverStyle{Color: s.Hover}, A11YRole: gg.AccessRoleButton, A11YCfg: gg.A11YCfg{A11YLabel: b.Label}}
		switch b.Kind {
		case Primary:
			fg = white
			c.Color, c.ColorBorder, c.Hover = s.Fill, s.Fill, gg.HoverStyle{Color: over(gg.RGBA(0, 0, 0, 24), s.Fill)}
		case Quiet, Symbol, Link:
			c.Color, c.ColorBorder, c.Shadow = gg.ColorTransparent, gg.ColorTransparent, nil
			fg = s.Accent
		}
		if b.Kind == Symbol {
			fg = s.Muted
			c.Width, c.Sizing, c.Padding = controlHeight, gg.FixedFixed, gg.NoPadding
			if b.Expanded {
				c.A11YState = gg.AccessStateExpanded
			}
		}
		if b.Kind == Link {
			// symbols have room of their own in their square
			left, right := float32(linkPad), float32(linkPad-5)
			if b.Icon != "" {
				left, right = linkPad-2, linkPad
			}
			c.Height, c.Padding, c.Spacing, c.Radius = 24, gg.NewPadding(0, right, 0, left), gg.SpacingPx(4), gg.RadiusPx(ItemRadius)
		}
		if b.Danger {
			fg = s.Bad
			if b.Kind == Primary {
				fg, c.Color, c.ColorBorder = white, dangerFill, dangerFill
				c.Hover = gg.HoverStyle{Color: over(gg.RGBA(0, 0, 0, 24), dangerFill)}
			}
		}
		path := w.EffID(b.ID)
		if len(b.items) > 0 {
			opens(w, path)
			b.Expanded = openAt(w, path) != nil
			if b.Expanded && b.Kind != Primary {
				c.Color = s.Hover
			}
		}
		if b.Busy {
			// it keeps the focus, which else would go to some other button
			if b.Kind != Primary {
				// on the color of a primary one it would not be seen
				fg = s.Muted
			}
			c.Focusable, c.Hover, c.A11YState = true, gg.HoverStyle{}, gg.AccessStateBusy
			c.OnClick = func(ctx gg.EventCtx) { ctx.Consume() }
			c.Content = append(c.Content, gg.SvgSpinner(gg.SvgSpinnerCfg{Kind: gg.SvgSpinner90Ring, Width: 14, Height: 14, Color: fg}))
		} else if b.Do == nil {
			c.Opacity, c.Hover, c.Disabled = gg.Some[float32](.5), gg.HoverStyle{}, true
		} else {
			if b.Saves {
				gg.StateMap[string, func(*gg.Window)](w, saving, 1).Set(saving, b.Do)
			}
			c.Focusable, c.ClickOnEnter, c.ClickOnSpace = true, true, true
			c.OnClick = func(ctx gg.EventCtx) {
				if len(b.items) > 0 {
					OpenMenu(ctx.Window, path, SpotOf(ctx), b.items)
				} else {
					b.Do(ctx.Window)
				}
				ctx.Consume()
			}
		}
		if b.OnEscape != nil || len(b.items) > 0 {
			c.OnKeyDown = func(ctx gg.EventCtx) {
				if menuKeys(path, b.items, ctx) {
					return
				}
				if len(b.items) > 0 && ctx.Event.KeyCode == gg.KeyDown {
					OpenMenu(ctx.Window, path, SpotOf(ctx), b.items)
					ctx.Consume()
					return
				}
				if b.OnEscape != nil && ctx.Event.KeyCode == gg.KeyEscape {
					b.OnEscape(ctx.Window)
					ctx.Consume()
				}
			}
		}
		if b.Icon != "" && !b.Busy {
			size := float32(controlIcon)
			if b.Kind == Link {
				size = 16 // it is a line of text
			}
			c.Content = append(c.Content, s.Icon(b.Icon, size, fg))
		}
		if b.Kind != Symbol {
			c.Content = append(c.Content, s.Text(b.Label, fg, SizeText, true))
			if len(b.items) > 0 {
				c.Content = append(c.Content, s.Icon(IconDown, 16, fg))
			} else if b.Kind == Link && b.Icon == "" {
				c.Content = append(c.Content, s.Icon(IconRight, 14, fg))
			}
		}
		if Focused(w, w.EffID(b.ID)) {
			if b.Kind == Primary {
				// the mark has the color of the button: a line sets it off
				c.Content = []gg.View{gg.Row(gg.ContainerCfg{Height: controlHeight - 5, Sizing: gg.FitFixed, Color: gg.ColorTransparent, ColorBorder: white, SizeBorder: gg.BorderPx(1.5), Radius: gg.RadiusPx(ButtonRadius - 2.5),
					Padding: gg.PadVH(0, 10.5), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: c.Content})}
				c.Padding = gg.PadAll(2)
			} else {
				s.Ring(&c)
			}
		}
		if b.Kind == Link && (b.Flush || b.FlushLeft) {
			// the area reaches past its place, so it has the same room on all sides
			over := map[bool]float32{true: -linkPad}
			return gg.Row(Bare(gg.ContainerCfg{Padding: gg.NewPadding(0, over[b.Flush], 0, over[b.FlushLeft]), Content: []gg.View{Glow(c)}}))
		}
		return Glow(c)
	})
	if b.Kind == Symbol && b.Tip == "" {
		b.Tip = b.Label
	}
	if b.Tip != "" || b.Keys != "" {
		return s.HintKeys(b.ID+"_tip", b.Tip, b.Keys, view)
	}
	return view
}

// dangerFill is behind white text in light and dark.
var dangerFill = rgb(0xb3261e)

// Option is a choice of a [Stage.Segment], [Picker] or
// [Stage.Choices]. Only lists show Color and Note, at the right end; they and
// the cards show Hint, below the label, and Icon.
type Option struct {
	Value, Label     string
	Hint, Icon, Note string
	Color            gg.Color
	// Period makes this segment open a calendar under it.
	Period func() Period
}

// SegmentID is the ID of the segment called id for value.
func SegmentID(id, value string) string { return id + "_" + value }

func (s *Stage) segmentWidth(o Option) float32 {
	width := s.TextWidth(o.Label, SizeText, false) + 28
	if o.Icon != "" {
		width += segmentIcon + segmentGap
	}
	if o.Note != "" {
		width += s.TextWidth(o.Note, SizeSmall, false) + segmentGap
	}
	return float32(math.Ceil(float64(width)))
}

const (
	segmentIcon = 16
	segmentGap  = 6
)

// segmentInset is the track seen around the segments.
const segmentInset = 3

// SegmentWidth is the width of a [Stage.Segment].
func (s *Stage) SegmentWidth(options []Option) float32 {
	w := float32(2 * segmentInset)
	for _, o := range options {
		w += s.segmentWidth(o)
	}
	return w
}

// Segment chooses one of a few options that are all in sight, which may have an
// Icon and a Note, such as a count. If it does not fit width, these are left
// out, and if that is not enough, the segments share it.
func (s *Stage) Segment(id string, options []Option, value string, width float32, pick func(*gg.Window, string)) gg.View {
	if s.SegmentWidth(options) > width && width > 0 {
		options = slices.Clone(options)
		for i := range options {
			options[i].Icon, options[i].Note = "", ""
		}
	}
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		each := float32(0)
		if s.SegmentWidth(options) > width {
			each = (width - 2*segmentInset) / float32(len(options))
		}
		var views []gg.View
		at, starts := float32(-1), []float32{0}
		for i, o := range options {
			on := o.Value == value
			if on {
				at = float32(i)
			}
			fg, wide := s.Muted, s.segmentWidth(o)
			label := o.Label
			if on {
				fg = s.Accent
			}
			if each > 0 {
				wide = each
				label = s.Short(label, SizeText, false, each-8)
			}
			face := []gg.View{s.Text(label, fg, SizeText, false)}
			if o.Icon != "" {
				face = append([]gg.View{s.Icon(o.Icon, segmentIcon, fg)}, face...)
			}
			if o.Note != "" {
				face = append(face, s.Text(o.Note, s.Muted, SizeSmall, false))
			}
			c := Bare(gg.ContainerCfg{ID: SegmentID(id, o.Value), Focusable: true, ClickOnSpace: true, ClickOnEnter: true, Width: wide, Height: controlHeight - 2*segmentInset, Sizing: gg.FixedFixed,
				Radius: gg.RadiusPx(FieldRadius - segmentInset), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, A11YRole: gg.AccessRoleRadioButton, A11YCfg: gg.A11YCfg{A11YLabel: o.Label},
				Hover: gg.HoverStyle{Color: s.Hover}, OnClick: func(ctx gg.EventCtx) { pick(ctx.Window, o.Value); ctx.Consume() },
				Spacing: gg.SpacingPx(segmentGap), Content: face})
			if on {
				c.Hover, c.A11YState = gg.HoverStyle{}, gg.AccessStateSelected
			}
			if o.Period != nil {
				path := w.EffID(c.ID)
				opens(w, path)
				c.OnClick = func(ctx gg.EventCtx) { openPeriod(ctx, path, o.Period); ctx.Consume() }
				c.OnKeyDown = func(ctx gg.EventCtx) { periodKeys(path, ctx) }
				if openAt(w, path) != nil {
					// Enter chooses a day then
					c.ClickOnSpace, c.ClickOnEnter = false, false
					if !on {
						c.Color = s.Hover
					}
				}
			}
			if Focused(w, w.EffID(c.ID)) {
				s.Ring(&c)
			}
			views = append(views, gg.Row(c))
			starts = append(starts, starts[i]+wide)
		}
		const high = controlHeight - 2*segmentInset
		whole := []gg.View{At(0, 0, Row(0, 0, views...))}
		if at >= 0 {
			// what is chosen lies behind the labels and glides to the next one
			x, end := Between(starts, Move(w, w.EffID(id)+":mark", at, Swift))
			whole = append([]gg.View{At(x, 0, gg.Row(Edged(Bare(gg.ContainerCfg{Width: end - x, Height: high, Sizing: gg.FixedFixed, Color: s.Selected, Radius: gg.RadiusPx(FieldRadius - segmentInset)}), s.Accent)))}, whole...)
		}
		views = []gg.View{gg.Canvas(Bare(gg.ContainerCfg{Width: starts[len(options)], Height: high, Sizing: gg.FixedFixed, Content: whole}))}
		return gg.Row(gg.ContainerCfg{Height: controlHeight, Sizing: gg.FitFixed, Color: s.Colors.Card, ColorBorder: s.Colors.Line, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(FieldRadius), Shadow: s.lift(), VAlign: gg.VAlignMiddle,
			Padding: gg.PadAll(segmentInset), Spacing: gg.NoSpacing, A11YRole: gg.AccessRoleRadioGroup, Content: views})
	})
}

// box is the square of a checkbox.
func (s *Stage) box(on bool) gg.View {
	c := gg.ContainerCfg{Width: 16, Height: 16, Sizing: gg.FixedFixed, Radius: gg.RadiusPx(4), Padding: gg.NoPadding, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
		Color: s.Colors.Card, ColorBorder: s.Field, SizeBorder: gg.BorderPx(.5)}
	if on {
		c.Color, c.ColorBorder = s.Fill, s.Fill
		c.Content = []gg.View{s.icon(IconCheck, 12, 3, white)}
	}
	return gg.Row(c)
}

// Checkbox is a checkbox without a visible label; label names it.
func (s *Stage) Checkbox(id, label string, on bool, toggle func(*gg.Window)) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		c := Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, A11YRole: gg.AccessRoleCheckbox, A11YCfg: gg.A11YCfg{A11YLabel: label}, Width: 24, Height: 24, Sizing: gg.FixedFixed,
			HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Radius: gg.RadiusPx(6), Content: []gg.View{s.box(on)},
			OnClick: func(ctx gg.EventCtx) { toggle(ctx.Window); ctx.Consume() }})
		if on {
			c.A11YState = gg.AccessStateChecked
		}
		if Focused(w, w.EffID(id)) {
			c.SizeBorder, c.ColorBorder = gg.BorderPx(2), s.Accent
		}
		return gg.Row(c)
	})
}

// CheckZone is a checkbox that takes clicks anywhere in it: width wide, as high
// as what it is in, with the box in the middle of the last boxed. toggle gets
// the event, for its modifiers. before, if any, is at its left end.
func (s *Stage) CheckZone(id, label string, on bool, width, boxed float32, toggle func(gg.EventCtx), before ...gg.View) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		around := gg.ContainerCfg{Width: 24, Height: 24, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Radius: gg.RadiusPx(6), Content: []gg.View{s.box(on)}}
		around = Bare(around)
		if Focused(w, w.EffID(id)) {
			s.Ring(&around)
		}
		c := Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, A11YRole: gg.AccessRoleCheckbox, A11YCfg: gg.A11YCfg{A11YLabel: label}, Width: width, Sizing: gg.FixedFill,
			Radius: gg.NoRadius, Spacing: gg.NoSpacing, VAlign: gg.VAlignMiddle,
			OnClick: func(ctx gg.EventCtx) {
				if ctx.Event.MouseButton != gg.MouseRight {
					toggle(ctx)
					ctx.Consume()
				}
			},
			Content: append(before, Cell(boxed, gg.Row(around)))})
		if on {
			c.A11YState = gg.AccessStateChecked
		}
		return gg.Row(c)
	})
}

// Disclosure is a row that opens and closes what follows it. Icon may be
// empty; the row then is smaller and quieter. Text it opens goes into body: it
// is part of the row then, also for the pointer.
func (s *Stage) Disclosure(id, icon, label string, width float32, open bool, toggle func(*gg.Window), body ...gg.View) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		arrow := IconDown
		if open {
			arrow = IconUp
		}
		c := Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnSpace: true, ClickOnEnter: true, A11YRole: gg.AccessRoleDisclosure, A11YCfg: gg.A11YCfg{A11YLabel: label}, Width: width, Height: 36, Sizing: gg.FixedFixed,
			Radius: gg.NoRadius, Padding: gg.PadVH(0, 16), Spacing: gg.SpacingPx(4), VAlign: gg.VAlignMiddle, Hover: gg.HoverStyle{Color: s.Hover},
			OnClick: func(ctx gg.EventCtx) { toggle(ctx.Window); ctx.Consume() }})
		if icon == "" {
			c.Content = []gg.View{s.Text(s.Short(label, SizeSmall, false, width-56), s.Muted, SizeSmall, false), s.Icon(arrow, 16, s.Muted)}
		} else {
			c.Height, c.Radius, c.Spacing = 44, gg.RadiusPx(CardRadius), gg.SpacingPx(12)
			c.Content = []gg.View{s.Icon(icon, 18, s.Good), s.Text(s.Short(label, SizeText, true, width-90), s.Colors.Text, SizeText, true), Gap(), s.Icon(arrow, 16, s.Muted)}
		}
		if open {
			c.A11YState = gg.AccessStateExpanded
		}
		if Focused(w, w.EffID(id)) {
			c.SizeBorder, c.ColorBorder = gg.BorderPx(2), s.Accent
			if icon == "" {
				c.Radius = gg.RadiusPx(8)
			}
		}
		if open && len(body) > 0 {
			line := Bare(gg.ContainerCfg{Width: width, Height: c.Height, Sizing: gg.FixedFixed, Padding: c.Padding, Spacing: c.Spacing, VAlign: gg.VAlignMiddle, Content: c.Content})
			c.Height, c.Sizing, c.Padding, c.Spacing, c.Content = 0, gg.FixedFit, gg.NoPadding, gg.NoSpacing, append([]gg.View{gg.Row(line)}, body...)
			return gg.Column(c)
		}
		return gg.Row(c)
	})
}

// Pill is a short count or state in color on area, with a tooltip.
func (s *Stage) Pill(id, text, tip string, c, area gg.Color) gg.View {
	return s.Hint(id, tip,
		s.badge(text, c, area))
}

// Label is a quiet pill, for a name among others.
func (s *Stage) Label(text string) gg.View {
	return gg.Row(Edged(Bare(gg.ContainerCfg{Height: 24, Sizing: gg.FitFixed, Color: s.Soft, Radius: gg.RadiusPx(6), Padding: gg.PadVH(0, 8), VAlign: gg.VAlignMiddle, Content: []gg.View{s.Text(text, s.Colors.Text, SizeSmall, false)}}), s.Muted))
}

// PillWidth is the width of a [Stage.Pill].
func (s *Stage) PillWidth(text string) float32 { return s.TextWidth(text, SizeSmall, true) + 16 }

// BarRoom is the least room between the end of a list and what is in it, so
// its scrollbar, which is drawn over the rows, touches nothing.
const BarRoom = 12

// Scrollbar is the thin scrollbar of everything that scrolls. What scrolls
// ends [BarRoom] or more before it, whether the bar shows or not. However long
// that is, there is enough of the bar to see and to grab.
func (s *Stage) Scrollbar() *gg.ScrollbarCfg {
	return &gg.ScrollbarCfg{Size: 4, MinThumbSize: 40, ColorThumb: s.Control, ColorBackground: gg.ColorTransparent}
}
