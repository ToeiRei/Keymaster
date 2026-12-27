// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the pictures of the deploy and verify steps, from the start
// to the outcome.

package deploy

import (
	"fmt"
	"math"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// The pictures are drawn, not loaded: they follow the theme's colors.

func rect(x, y, w, h, r float32, fill, extra string) string {
	return fmt.Sprintf(`<rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill="%s" %s/>`, x, y, w, h, r, fill, extra)
}

func outline(color string) string { return `stroke="` + color + `" stroke-width="1.5"` }

// dotDelay is how much later, in rounds, the dot of a line starts than that of
// the line before.
const dotDelay = .22

// startPicture shows Keymaster and three hosts, with keys on their way: to
// the hosts for a deploy, back from them while reading.
func (f *flow) startPicture(s *stage.Stage) gg.View {
	const vw, vh = 400, 144
	hosts := [...]float32{24, 72, 120}
	card, line, control, selected, mark := s.Hex(s.Colors.Card), s.Hex(s.Colors.Line), s.Hex(s.Control), s.Hex(s.Selected), s.Hex(s.Mark)
	toHosts := f.kind == Deploy && f.step != comparing
	var b strings.Builder
	b.WriteString(rect(0, 30, 400, 84, 42, selected, "") + rect(32, 20, 128, 104, 10, card, outline(control)))
	fmt.Fprintf(&b, `<path d="M64 20V124" stroke="%s" stroke-width="1.5"/><circle cx="44" cy="33" r="3.5" fill="%s"/>`, line, mark)
	for i := range 4 {
		c := line
		if i == 0 {
			c = mark
		}
		b.WriteString(rect(40, 46+float32(i)*11, 16, 4, 2, c, ""))
	}
	b.WriteString(rect(74, 34, 40, 5, 2.5, control, "") + rect(74, 48, 74, 44, 8, selected, outline(mark)) + rect(74, 102, 56, 5, 2.5, line, ""))
	for i, y := range hosts {
		dot := s.Hex(s.Good)
		if !toHosts {
			dot = control
		}
		b.WriteString(rect(256, y-18, 112, 36, 8, card, outline(control)) + fmt.Sprintf(`<circle cx="270" cy="%g" r="3.5" fill="%s"/>`, y, dot))
		b.WriteString(rect(282, y-7, []float32{44, 34, 40}[i], 5, 2.5, control, "") + rect(282, y+3, []float32{28, 40, 24}[i], 4, 2, line, ""))
		if toHosts {
			fmt.Fprintf(&b, `<circle cx="350" cy="%g" r="9" fill="%s"/><path d="M345.5 %gl3.5 3.5 6-7" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`, y, s.Hex(s.GoodArea), y, s.Hex(s.Good))
		} else {
			fmt.Fprintf(&b, `<circle cx="350" cy="%g" r="6" fill="none" stroke="%s" stroke-width="2"/><path d="M354.5 %gl5 5" stroke="%s" stroke-width="2.5" stroke-linecap="round"/>`, y-1, mark, y+3.5, mark)
		}
	}

	width := min(360, s.Width-48)
	k, color := width/vw, s.Mark
	version := uint64(width)<<40 ^ uint64(color.B)<<32
	var at [len(hosts)]float32
	for i := range at {
		t, on := f.dots.Pass(float32(i) * dotDelay)
		if !on {
			t = -1
		}
		at[i] = t
		version = version*31 + uint64(math.Float32bits(t))
	}
	if toHosts {
		version++
	}
	flow := gg.DrawCanvas(gg.DrawCanvasCfg{ID: "flow_picture", Width: width, Height: vh * k, Sizing: gg.FixedFixed, Color: gg.ColorTransparent,
		Version: version,
		OnDraw: func(dc *gg.DrawContext) {
			for i, y := range hosts {
				dc.CubicBezier(161*k, 72*k, 208*k, 72*k, 208*k, y*k, 255*k, y*k, color, 2*k)
				t := at[i]
				if t < 0 {
					continue
				}
				if !toHosts {
					t = 1 - t
				}
				u := 1 - t
				dc.FilledCircle((u*u*u*160+3*u*t*208+t*t*t*256)*k, (u*u*u*72+3*u*u*t*72+3*u*t*t*y+t*t*t*y)*k, 4*k, color)
			}
		}})
	return gg.Canvas(stage.Bare(gg.ContainerCfg{Width: width, Height: vh * k, Sizing: gg.FixedFixed, Content: []gg.View{
		stage.Picture(b.String(), vw, vh, width), stage.At(0, 0, flow), stage.At(97*k, 56*k, s.Icon(stage.IconKey, 28*k, s.Mark))}}))
}

// diffPicture shows two lists, what is there and what should be.
func diffPicture(s *stage.Stage, kind Kind) gg.View {
	card, line, control := s.Hex(s.Colors.Card), s.Hex(s.Colors.Line), s.Hex(s.Control)
	var b strings.Builder
	b.WriteString(rect(0, 26, 360, 72, 36, s.Hex(s.Selected), ""))
	sheet := func(x float32, marked int, fg, area gg.Color, plus bool, widths ...float32) {
		b.WriteString(rect(x, 8, 120, 108, 10, card, outline(control)) + rect(x+12, 20, 40, 5, 2.5, control, ""))
		for i, w := range widths {
			y := 34 + float32(i)*19
			if i != marked {
				b.WriteString(rect(x+26, y+5, w, 5, 2.5, line, "") + fmt.Sprintf(`<circle cx="%g" cy="%g" r="2.5" fill="%s"/>`, x+17, y+7.5, line))
				continue
			}
			sign := fmt.Sprintf("M%g %gh6", x+14, y+7.5)
			if plus {
				sign += fmt.Sprintf("M%g %gv6", x+17, y+4.5)
			}
			b.WriteString(rect(x+8, y, 104, 15, 4, s.Hex(area), "") + rect(x+26, y+5, w, 5, 2.5, s.Hex(fg), ""))
			fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1.8" stroke-linecap="round"/>`, sign, s.Hex(fg))
		}
	}
	sheet(24, 1, s.Bad, s.BadArea, false, 62, 48, 70, 40)
	sheet(216, 3, s.Good, s.GoodArea, true, 62, 70, 40, 56)
	between := "M172 62h15M181 56l6 6-6 6"
	if kind == Verify {
		between = "M173 58h14M173 66h14M184 53l-8 18"
	}
	fmt.Fprintf(&b, `<circle cx="180" cy="62" r="20" fill="%s" stroke="%s" stroke-width="1"/><path d="%s" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`, card, line, between, s.Hex(s.Accent))
	return stage.Picture(b.String(), 360, 124, min(320, s.Width-48))
}

// outcome is how something ended.
type outcome int

const (
	good outcome = iota
	warn
	bad
)

// donePicture shows a list of hosts with a seal.
func donePicture(s *stage.Stage, o outcome) gg.View {
	fg, area := s.Hex(s.Good), s.Hex(s.GoodArea)
	switch o {
	case warn:
		fg, area = s.Hex(s.Warn), s.Hex(s.WarnArea)
	case bad:
		fg, area = s.Hex(s.Bad), s.Hex(s.BadArea)
	}
	card := s.Hex(s.Colors.Card)
	var b strings.Builder
	fmt.Fprintf(&b, `<circle cx="160" cy="88" r="80" fill="%s"/>`, area)
	for i, w := range []float32{56, 72, 44} {
		y := 40 + float32(i)*34
		b.WriteString(rect(96, y, 128, 28, 6, card, outline(s.Hex(s.Control))) + fmt.Sprintf(`<circle cx="110" cy="%g" r="3.5" fill="%s"/>`, y+14, fg) + rect(122, y+11, w, 6, 3, s.Hex(s.Colors.Line), ""))
	}
	fmt.Fprintf(&b, `<circle cx="224" cy="136" r="28" fill="%s"/><circle cx="224" cy="136" r="24" fill="%s"/>`, card, fg)
	if o == good {
		fmt.Fprintf(&b, `<path d="M213 137l8 8 15-17" fill="none" stroke="%s" stroke-width="4" stroke-linecap="round" stroke-linejoin="round"/>`, card)
	} else {
		fmt.Fprintf(&b, `<path d="M224 125v13" stroke="%s" stroke-width="4" stroke-linecap="round"/><circle cx="224" cy="146.5" r="2.2" fill="%s"/>`, card, card)
	}
	for _, d := range []string{"M64 40L52 32", "M56 88L42 88", "M64 136L52 144", "M256 40L268 32", "M264 88L278 88"} {
		fmt.Fprintf(&b, `<path d="%s" stroke="%s" stroke-width="2.5" stroke-linecap="round"/>`, d, fg)
	}
	return stage.Picture(b.String(), 320, 176, 280)
}
