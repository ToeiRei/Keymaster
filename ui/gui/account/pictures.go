// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the pictures of the account setup and of the empty account
// list.

package account

import (
	"fmt"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// The pictures are drawn, not loaded: they follow the theme's colors.

// paint are the colors of a picture.
type paint struct {
	// logo draws the logo at x, y
	logo func(x, y, size float32) string

	card, line, control, selected, mark, good, goodArea, bad, badArea string
}

func paintOf(s *stage.Stage) paint {
	return paint{s.LogoPicture, s.Hex(s.Colors.Card), s.Hex(s.Colors.Line), s.Hex(s.Control), s.Hex(s.Selected), s.Hex(s.Mark),
		s.Hex(s.Good), s.Hex(s.GoodArea), s.Hex(s.Bad), s.Hex(s.BadArea)}
}

func rect(x, y, w, h, r float32, fill, extra string) string {
	return fmt.Sprintf(`<rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill="%s" %s/>`, x, y, w, h, r, fill, extra)
}

func circle(x, y, r float32, fill, extra string) string {
	return fmt.Sprintf(`<circle cx="%g" cy="%g" r="%g" fill="%s" %s/>`, x, y, r, fill, extra)
}

func stroke(d, color string, width float32) string {
	return fmt.Sprintf(`<path d="%s" fill="none" stroke="%s" stroke-width="%g" stroke-linecap="round" stroke-linejoin="round"/>`, d, color, width)
}

func outline(color string) string { return `stroke="` + color + `" stroke-width="1.5"` }

// keyShape draws the key icon at x, y.
func keyShape(x, y, scale float32, color string) string {
	return fmt.Sprintf(`<g transform="translate(%g %g) scale(%g)">`, x, y, scale) +
		stroke("M15.5 7.5a1 1 0 1 0 0 .01M10.3 13.7L4 20v0h3v-2h2v-2h2l1.3-1.3A5.5 5.5 0 1 0 10.3 13.7z", color, 1.7) + `</g>`
}

// window is a program window with its navigation at x, y.
func (c paint) window(x, y, w, h float32) string {
	out := rect(x, y, w, h, 10, c.card, outline(c.control)) + stroke(fmt.Sprintf("M%g %gV%g", x+32, y, y+h), c.line, 1.5) + c.logo(x+6, y+6, 15)
	for i := range 4 {
		fill := c.line
		if i == 0 {
			fill = c.mark
		}
		out += rect(x+8, y+26+float32(i)*11, 16, 4, 2, fill, "")
	}
	return out
}

// server is host i of a picture, done if ok.
func (c paint) server(x, y float32, i int, ok bool) string {
	dot := c.control
	if ok {
		dot = c.good
	}
	out := rect(x, y, 112, 36, 8, c.card, outline(c.control)) + circle(x+14, y+18, 3.5, dot, "") +
		rect(x+26, y+11, []float32{44, 34, 40}[i], 5, 2.5, c.control, "") + rect(x+26, y+21, []float32{28, 40, 24}[i], 4, 2, c.line, "")
	if ok {
		out += circle(x+94, y+18, 9, c.goodArea, "") + stroke(fmt.Sprintf("M%g %gl3.5 3.5 6-7", x+89.5, y+18), c.good, 2)
	}
	return out
}

// welcomePicture shows Keymaster with its keys on their way to three hosts.
func welcomePicture(s *stage.Stage, width float32) gg.View {
	c := paintOf(s)
	var b strings.Builder
	b.WriteString(rect(0, 40, 440, 112, 56, c.selected, ""))
	ys := [...]float32{28, 96, 164}
	for _, y := range ys {
		b.WriteString(stroke(fmt.Sprintf("M184 96C240 96 232 %g 288 %g", y, y), c.mark, 2) + circle(236, (96+y)/2, 4, c.mark, ""))
	}
	b.WriteString(c.window(40, 32, 144, 128) + rect(84, 46, 48, 6, 3, c.control, "") + rect(84, 62, 88, 56, 8, c.selected, outline(c.mark)) +
		s.LogoPicture(106, 68, 44) + rect(84, 130, 64, 5, 2.5, c.line, "") + rect(84, 142, 40, 5, 2.5, c.line, ""))
	for i, y := range ys {
		b.WriteString(c.server(288, y-18, i, true))
	}
	return stage.Picture(b.String(), 440, 192, width)
}

// connectPicture shows Keymaster and a host; phase from 0 moves dots from
// one to the other, below 0 they rest.
func connectPicture(s *stage.Stage, width, phase float32) gg.View {
	c := paintOf(s)
	var b strings.Builder
	b.WriteString(rect(8, 24, 304, 72, 36, c.selected, "") + c.window(32, 12, 112, 96) + rect(74, 26, 40, 5, 2.5, c.control, "") +
		keyShape(86, 42, 1.4, c.mark) + rect(74, 88, 56, 5, 2.5, c.line, "") + c.server(192, 42, 0, false))
	if phase < 0 {
		b.WriteString(`<path d="M150 60H186" stroke="` + c.mark + `" stroke-width="2" stroke-dasharray="2 6" stroke-linecap="round"/>`)
	} else {
		for i := range 3 {
			at := phase + float32(i)/3
			if at >= 1 {
				at--
			}
			b.WriteString(circle(146+44*at, 60, 4, c.mark, ""))
		}
	}
	return stage.Picture(b.String(), 320, 120, width)
}

// keysPicture shows the keys found, the kept ones checked.
func keysPicture(s *stage.Stage, width float32) gg.View {
	c := paintOf(s)
	var b strings.Builder
	b.WriteString(rect(8, 24, 304, 72, 36, c.selected, "") + c.window(40, 12, 240, 96) + rect(84, 32, 42, 66, 8, c.selected, "") +
		keyShape(89, 49, 1.3, c.mark) + rect(138, 20, 44, 5, 2.5, c.control, ""))
	for i, long := range []float32{72, 56, 64} {
		y := 32 + float32(i)*24
		kept := i < 2
		area, edge, bar := c.card, c.control, c.line
		if kept {
			area, edge, bar = c.selected, c.mark, c.control
		}
		b.WriteString(rect(138, y, 128, 18, 5, area, outline(edge)))
		if kept {
			b.WriteString(rect(144, y+4, 10, 10, 3, c.mark, outline(c.mark)) + stroke(fmt.Sprintf("M146.5 %gl2 2 3.5-4", y+9), c.card, 1.6))
		} else {
			b.WriteString(rect(144, y+4, 10, 10, 3, c.card, outline(c.control)))
		}
		b.WriteString(rect(162, y+7, long, 4, 2, bar, ""))
	}
	return stage.Picture(b.String(), 320, 120, width)
}

// seal is a list of hosts with a mark of how it went.
func seal(s *stage.Stage, width float32, ok bool) gg.View {
	c := paintOf(s)
	area, tone := c.badArea, c.bad
	if ok {
		area, tone = c.goodArea, c.good
	}
	var b strings.Builder
	b.WriteString(circle(160, 88, 80, area, ""))
	for i, long := range []float32{56, 72, 44} {
		y := 40 + float32(i)*34
		dot := tone
		if !ok && i != 1 {
			dot = c.control
		}
		b.WriteString(rect(96, y, 128, 28, 6, c.card, outline(c.control)) + circle(110, y+14, 3.5, dot, "") + rect(122, y+11, long, 6, 3, c.line, ""))
	}
	b.WriteString(circle(224, 136, 28, c.card, "") + circle(224, 136, 24, tone, ""))
	if ok {
		b.WriteString(stroke("M213 137l8 8 15-17", c.card, 4))
	} else {
		b.WriteString(stroke("M215 127l18 18M233 127l-18 18", c.card, 4))
	}
	return stage.Picture(b.String(), 320, 176, width)
}

func donePicture(s *stage.Stage, width float32) gg.View { return seal(s, width, true) }

func failedPicture(s *stage.Stage, width float32) gg.View { return seal(s, width, false) }

// emptyPicture shows an empty list of accounts with a place for the first.
func emptyPicture(s *stage.Stage) gg.View {
	c := paintOf(s)
	var b strings.Builder
	b.WriteString(rect(16, 40, 288, 100, 50, c.selected, "") + rect(40, 16, 240, 168, 12, c.card, outline(c.control)) +
		stroke("M88 16V184", c.line, 1.5) + s.LogoPicture(50, 23, 18) + rect(52, 48, 24, 6, 3, c.mark, ""))
	for i := range 4 {
		b.WriteString(rect(52, 64+float32(i)*16, 24, 6, 3, c.line, ""))
	}
	b.WriteString(rect(104, 36, 56, 8, 4, c.control, ""))
	for i, long := range []float32{72, 54} {
		y := 56 + float32(i)*36
		b.WriteString(rect(104, y, 160, 28, 6, c.card, outline(c.line)) + circle(118, y+14, 4, c.control, "") + rect(130, y+11, long, 6, 3, c.line, ""))
	}
	b.WriteString(rect(104, 128, 160, 28, 6, c.selected, `stroke="`+c.mark+`" stroke-width="1.5" stroke-dasharray="4 4"`) + stroke("M178 142h12M184 136v12", c.mark, 1.8) +
		circle(272, 156, 26, c.card, "") + circle(272, 156, 22, c.mark, ""))
	for _, y := range []float32{147, 158} {
		b.WriteString(rect(262, y, 20, 8, 2, "none", `stroke="`+c.card+`" stroke-width="1.8"`) + circle(266.5, y+4, 1.2, c.card, ""))
	}
	return gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FitFit, Padding: gg.NewPadding(0, 0, 8, 0), Content: []gg.View{stage.Picture(b.String(), 320, 208, 288)}}))
}
