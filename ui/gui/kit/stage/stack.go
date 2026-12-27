// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows several banners about a page as a stack with the most
// important one on top.

package stage

import (
	"slices"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Note is what a banner of a [Stage.Stack] tells, see [Stage.Banner].
type Note struct {
	Tone  Tone
	Icon  string
	Title string
	Said
	Buttons []gg.View
}

// weight sorts notes: what is broken first, what is only worth knowing last.
func (n Note) weight() int {
	switch n.Tone {
	case ToneBad:
		return 0
	case ToneWarn:
		return 1
	}
	return 2
}

const (
	// stackEdges is how many cards show behind the first, each stackInset
	// narrower than the one before it on both sides
	stackEdges = 2
	stackInset = 14
	// stackEdge is what shows of such a card, stackOut under the pointer. It
	// is less than the room a banner has below its text.
	stackEdge, stackOut = 8, 12
	// stackGap is the room between the banners of an open stack
	stackGap = 12
	// stackRoom is what the button that opens a stack takes of the text
	stackRoom = 30
	// stackShade is the room around a card for its edge and its shadow
	stackShade = 8
)

// StackOpenID and StackCloseID are the buttons of the [Stage.Stack] id.
func StackOpenID(id string) string  { return id + "_open" }
func StackCloseID(id string) string { return id + "_close" }

// Stack is one or more notes about a page. Of several, the most important one
// lies on top and the edges of the others show below it, a little more under
// the pointer; a click lays them out, and a button below them stacks them
// again. open is whether they are laid out, turn changes it.
func (s *Stage) Stack(id string, width float32, open bool, turn func(*gg.Window), notes ...Note) gg.View {
	if len(notes) == 1 {
		return gg.Row(s.note(width, notes[0], 0))
	}
	notes = slices.Clone(notes)
	slices.SortStableFunc(notes, func(a, b Note) int { return a.weight() - b.weight() })
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		to := float32(0)
		if open {
			to = 1
		}
		path := w.EffID(id)
		p := Move(w, path+":open", to, Swift)
		change := func(pressed, focus string) func(*gg.Window) {
			return func(w *gg.Window) {
				keys := pressed != "" && Focused(w, path+":"+pressed)
				turn(w)
				if keys {
					// the button that was pressed is gone
					w.SetFocus(path + ":" + focus)
				}
				w.InvalidateLayout()
			}
		}
		more := len(notes) - 1
		first := notes[0]
		if !open {
			titles := make([]string, more)
			for i, n := range notes[1:] {
				titles[i] = n.Title
			}
			label := i18n.T("gui.stack.more", more)
			if more == 1 {
				label = i18n.T("gui.stack.more_one")
			}
			first.Buttons = append([]gg.View{s.Button(Button{ID: StackOpenID(id), Label: label, Kind: Link, Icon: IconDown, Tip: strings.Join(titles, "\n"), Do: change(StackOpenID(id), StackCloseID(id))})}, first.Buttons...)
		}
		views := []gg.View{gg.Row(s.note(width, first, stackRoom))}
		edge := between(stackEdge, stackOut, nearIn(w, path, Gone))
		shown := float32(0)
		for i, n := range notes[1:] {
			deep := float32(min(i+1, stackEdges))
			from := edge
			if i >= stackEdges {
				from = 0
			} else {
				shown += edge
			}
			in := between(deep*stackInset, 0, p)
			// the text is wrapped as in the open stack all the way
			card := s.note(width, n, stackRoom)
			card.Width = width - 2*in
			if p >= 1 {
				views = append(views, gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(stackGap, 0, 0, 0), Content: []gg.View{gg.Row(card)}})))
				continue
			}
			// it comes out from below the one before it: its end shows first
			// a card behind another one is a little darker and has a clear edge
			card.Color, card.ColorBorder = Toward(Toward(card.Color, s.Soft, .5), card.Color, p), Toward(Faint(s.Control, .3), card.ColorBorder, p)
			full := s.noteHeight(width, n, stackRoom)
			seen := between(from, full, p)
			// its end is where it is told to be, whatever the text takes
			card.Height, card.Sizing = full, gg.FixedFixed
			if p == 0 {
				card.Content = nil
			}
			shade := float32(stackShade)
			if seen == 0 {
				shade = 0
			}
			views = append(views, gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(between(0, stackGap, p), 0, 0, in), Content: []gg.View{
				// cut off only at the top, where the one before it lies
				gg.Canvas(Bare(gg.ContainerCfg{Width: width - 2*in, Height: seen, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Content: []gg.View{
					At(-shade, 0, gg.Canvas(Bare(gg.ContainerCfg{Width: width - 2*in + 2*shade, Height: seen + shade, Sizing: gg.FixedFixed, Radius: gg.NoRadius, Clip: true, Content: []gg.View{At(shade, seen-full, gg.Row(card))}})))}}))}})))
		}
		// what is below the stack stays where it is under the pointer
		rest := float32(min(more, stackEdges)*stackOut) - shown
		const foot = 6 + 24
		below := Bare(gg.ContainerCfg{Width: width, Height: between(rest, foot, p), Sizing: gg.FixedFixed, HAlign: gg.HAlignRight, VAlign: gg.VAlignBottom})
		if open {
			below.Content = []gg.View{s.Button(Button{ID: StackCloseID(id), Label: i18n.T("gui.stack.close"), Kind: Link, Icon: IconUp, Do: change(StackCloseID(id), StackOpenID(id))})}
			Fade(&below, p)
		}
		views = append(views, gg.Row(below))
		c := Bare(gg.ContainerCfg{ID: id, Width: width, Sizing: gg.FixedFit, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: views, A11YRole: gg.AccessRoleGroup})
		if !open {
			c.OnHover = keepHover
			c.OnClick = func(ctx gg.EventCtx) {
				change("", "")(ctx.Window)
				ctx.Consume()
			}
		}
		return gg.Column(c)
	})
}

// noteHeight is how high [Stage.note] is.
func (s *Stage) noteHeight(width float32, n Note, spare float32) float32 {
	inner, bold := noteRoom(width, n, spare)
	lines := func(text string, size float32, bold bool) float32 {
		if text == "" {
			return 0
		}
		st := style(s.Colors.Text, size, bold)
		high := st.Size * 1.3
		if m := s.W.TextMeasurer(); m != nil {
			high = m.FontHeight(st) + s.above(st)
		}
		return float32(len(s.Lines(text, size, bold, inner)))*(high+2) - 2
	}
	high := lines(n.Title, SizeText, bold)
	if n.Text != "" {
		high += 2 + lines(n.Text, SizeSmall, false)
	}
	if len(n.Buttons) > 0 {
		if width < noteTight {
			high += 10 + controlHeight
		} else {
			high = max(high, controlHeight)
		}
	}
	return max(high, noteTile) + 2*notePad + 1
}
