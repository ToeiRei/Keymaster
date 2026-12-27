// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the bar of accounts by state and the tooltip and legend
// helpers used with charts.

package insight

import (
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// LegendID is the ID of the legend entry for st in a [StateBar].
func LegendID(st State) string {
	return "state_" + st.Filter()
}

// ShowState goes to the accounts in the state st.
func ShowState(w *gg.Window, st State) {
	kit.GoTo(w, kit.Place{Page: "accounts", Filters: map[string][]string{"state": {st.Filter()}}})
}

// Hover returns v with a tooltip.
func Hover(s *stage.Stage, id, text string, v gg.View) gg.View {
	return s.Hint(id, text, v)
}

// tipLines is how many lines a tip has; the page behind it shows them all.
const tipLines = 3

// Names are the lines of a [stage.Stage.TextDetails] on names, summed up.
func Names(names []string) []stage.Detail {
	lines := make([]stage.Detail, len(names))
	for i, n := range names {
		lines[i].Label = n
	}
	return SumUp(lines)
}

// SumUp returns the first of lines and how many more there are.
func SumUp(lines []stage.Detail) []stage.Detail {
	if more := len(lines) - tipLines; more > 1 {
		return append(lines[:tipLines:tipLines], stage.Detail{Label: i18n.T("gui.insight.tip_more", more)})
	}
	return lines
}

// OpLines are the lines of a [stage.Stage.Details] on what was done; what
// did not happen is left out.
func OpLines(s *stage.Stage, deploys, verifies, failed int) []stage.Detail {
	p := s.Charts()
	var lines []stage.Detail
	for _, l := range []struct {
		n    int
		c    gg.Color
		name string
	}{{deploys, p.Series1, "gui.analytics.tile.deploys"}, {verifies, p.Series2, "gui.analytics.tile.verifies"}, {failed, s.Bad, "gui.analytics.tile.failed"}} {
		if l.n > 0 {
			lines = append(lines, stage.Detail{Color: l.c, Label: i18n.T(l.name), Value: strconv.Itoa(l.n)})
		}
	}
	return lines
}

// Square is the mark of a series in a legend.
func Square(c gg.Color) gg.View {
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: 10, Height: 10, Sizing: gg.FixedFixed, Color: c, Radius: gg.RadiusPx(3)}))
}

// StateBar is the card with the number of accounts, one bar divided by their
// states and a legend. A part and its legend entry lead to those accounts.
func StateBar(s *stage.Stage, width float32, n [States]int) gg.View {
	const pad, gap, height, least = 16, 2, 16, 6
	inner := width - 2*pad
	total, parts := 0, 0
	for _, c := range n {
		total += c
		if c > 0 {
			parts++
		}
	}
	p := s.Charts()
	widths := Shares(n[:], inner-gap*float32(max(0, parts-1)), least)
	var bar, legend []gg.View
	grown := stage.Grow(s.W, "states", 0)
	for st := range States {
		if n[st] == 0 {
			continue
		}
		text := strconv.Itoa(n[st]) + " " + st.Name()
		bar = append(bar, s.Details(LegendID(st)+"_part", st.Name(), []stage.Detail{{Color: st.Color(p), Label: i18n.T("gui.insight.accounts"), Value: strconv.Itoa(n[st])}}, gg.Row(stage.Bare(gg.ContainerCfg{ID: LegendID(st) + "_part", Width: widths[st] * grown, Height: height, Sizing: gg.FixedFixed, Color: st.Color(p), Radius: gg.RadiusPx(3),
			OnClick: func(ctx gg.EventCtx) { ShowState(ctx.Window, st); ctx.Consume() }}))))
		legend = append(legend, legendEntry(s, st, n[st], text))
	}
	if total == 0 {
		bar = append(bar, gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, Height: height, Sizing: gg.FixedFixed, Color: s.Track, Radius: gg.RadiusPx(3)})))
	}
	title := Count("gui.insight.accounts", total)
	head := []gg.View{s.Text(title, s.Colors.Text, stage.SizeText, true), stage.Gap()}
	if hint := i18n.T("gui.insight.click_hint"); s.TextWidth(title, stage.SizeText, true)+s.TextWidth(hint, stage.SizeSmall, false)+24 < inner {
		head = append(head, s.Text(hint, s.Muted, stage.SizeSmall, false))
	}
	c := s.Card(width,
		gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, VAlign: gg.VAlignMiddle, Content: head})),
		gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(gap), A11YCfg: gg.A11YCfg{A11YLabel: i18n.T("gui.insight.bar_label")}, Content: bar})),
		// the entries bring their own room for the hover and focus
		stage.Flow(inner+12, 4, legend...))
	// the border takes its part of the room
	c.Padding, c.Spacing = gg.PadAll(pad-.5), gg.SpacingPx(10)
	stage.Seen(&c, "states")
	return gg.Column(c)
}

func legendEntry(s *stage.Stage, st State, n int, label string) gg.View {
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		id := LegendID(st)
		c := stage.Bare(gg.ContainerCfg{ID: id, Focusable: true, ClickOnEnter: true, ClickOnSpace: true, A11YRole: gg.AccessRoleLink, A11YCfg: gg.A11YCfg{A11YLabel: label},
			Height: 28, Sizing: gg.FitFixed, Padding: gg.NewPadding(0, 10, 0, 2), Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Radius: gg.RadiusPx(6), Hover: gg.HoverStyle{Color: s.Hover},
			OnClick: func(ctx gg.EventCtx) { ShowState(ctx.Window, st); ctx.Consume() },
			Content: []gg.View{Square(st.Color(s.Charts())), s.Text(strconv.Itoa(n), s.Colors.Text, stage.SizeText, true), s.Text(st.Name(), s.Colors.Text, stage.SizeText, false)}})
		if stage.Focused(w, w.EffID(id)) {
			c.SizeBorder, c.ColorBorder = gg.BorderPx(2), s.Accent
			c.Padding = gg.NewPadding(0, 8, 0, 0)
		}
		return gg.Row(c)
	})
}

// Shares divides room among counts, at least least for any above 0.
func Shares(counts []int, room, least float32) []float32 {
	out := make([]float32, len(counts))
	fixed := make([]bool, len(counts))
	for again := true; again; {
		again = false
		total, left := 0, room
		for i, c := range counts {
			if fixed[i] {
				left -= least
			} else {
				total += c
			}
		}
		for i, c := range counts {
			switch {
			case fixed[i]:
				out[i] = least
			case c > 0:
				out[i] = left * float32(c) / float32(total)
				if out[i] < least {
					fixed[i], again = true, true
				}
			}
		}
	}
	return out
}
