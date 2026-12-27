// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the small sketched pictures for empty pages and searches
// without a match.

package stage

import (
	"fmt"
	"strings"
	"unicode/utf8"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Sketch is the picture of a page that has nothing to show yet: a small
// window with the page's icon, and in it drawing, which uses the colors of
// ink. It is 320 by 208 units, drawn width wide. Without an icon it has no badge.
func (s *Stage) Sketch(icon string, drawing func(ink Ink) string, width float32) gg.View {
	ink := s.Ink()
	var b strings.Builder
	b.WriteString(ink.Rect(16, 48, 288, 112, 56, ink.Selected, ""))
	b.WriteString(ink.Rect(40, 20, 240, 168, 12, ink.Card, `stroke="`+ink.Control+`" stroke-width="1.5"`))
	fmt.Fprintf(&b, `<path d="M88 20V188" stroke="%s" stroke-width="1.5"/>`, ink.Line)
	b.WriteString(s.SketchLogo())
	for i := range 5 {
		c := ink.Line
		if i == 0 {
			c = ink.Mark
		}
		b.WriteString(ink.Rect(52, 52+float32(i)*16, 24, 6, 3, c, ""))
	}
	b.WriteString(ink.Rect(104, 40, 56, 8, 4, ink.Control, ""))
	b.WriteString(drawing(ink))
	if icon != "" {
		fmt.Fprintf(&b, `<circle cx="272" cy="160" r="26" fill="%s"/><circle cx="272" cy="160" r="22" fill="%s"/>`, ink.Card, s.Hex(s.Fill))
		fmt.Fprintf(&b, `<g transform="translate(261 149) scale(.917)"><path d="%s" fill="none" stroke="#ffffff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></g>`, icon)
	}
	return Picture(b.String(), 320, 208, width)
}

// SketchLogo is the logo above the navigation of the small window in a
// [Stage.Sketch] and in what else draws one like it.
func (s *Stage) SketchLogo() string { return s.LogoPicture(50, 27, 18) }

// Ink are the colors of a [Sketch], as SVG writes them.
type Ink struct {
	Card, Line, Control, Mark, Selected string
}

// Ink are the colors of a drawing on a card.
func (s *Stage) Ink() Ink {
	return Ink{
		Card: s.Hex(s.Colors.Card), Line: s.Hex(s.Colors.Line), Control: s.Hex(s.Control),
		Mark: s.Hex(s.Mark), Selected: s.Hex(s.Selected),
	}
}

// Rect is a rounded rectangle; extra are more attributes.
func (Ink) Rect(x, y, w, h, r float32, fill, extra string) string {
	return fmt.Sprintf(`<rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill="%s" %s/>`, x, y, w, h, r, fill, extra)
}

// lens is where the lens of [Stage.NothingFound] stands, on the lines it looks
// at.
var lens = [][2]float32{{206, 100}, {142, 132}, {178, 68}}

// NothingFound is the picture of a search without a match: a list whose lines
// are all blank, and a lens over it. With each letter of query it goes on to
// another line. id tells it from other ones.
func (s *Stage) NothingFound(id, query string, width float32) gg.View {
	k := width / 320
	list := s.Sketch("", func(ink Ink) string {
		var b strings.Builder
		for i, w := range []float32{56, 80, 44} {
			y := 60 + float32(i)*32
			b.WriteString(ink.Rect(104, y, 160, 24, 6, ink.Card, `stroke="`+ink.Line+`" stroke-width="1.5" stroke-dasharray="5 4"`))
			fmt.Fprintf(&b, `<circle cx="117" cy="%g" r="3.5" fill="%s"/>`, y+12, ink.Line)
			b.WriteString(ink.Rect(128, y+9, w, 6, 3, ink.Line, ""))
		}
		return b.String()
	}, width)
	ink := s.Ink()
	glass := Picture(fmt.Sprintf(`<path d="M46 46L62 62" fill="none" stroke="%[1]s" stroke-width="12" stroke-linecap="round"/><path d="M46 46L62 62" fill="none" stroke="%[2]s" stroke-width="7" stroke-linecap="round"/>`+
		`<circle cx="30" cy="30" r="25" fill="%[1]s"/><circle cx="30" cy="30" r="21" fill="%[3]s" stroke="%[2]s" stroke-width="4"/><path d="M24 24L36 36M36 24L24 36" fill="none" stroke="%[2]s" stroke-width="3" stroke-linecap="round"/>`,
		ink.Card, ink.Mark, ink.Selected), 72, 72, 72*k)
	return gg.ViewFunc(func(w *gg.Window) gg.View {
		at := lens[utf8.RuneCountInString(query)%len(lens)]
		x, y := Move(w, id+"_lens_x", at[0], Gone), Move(w, id+"_lens_y", at[1], Gone)
		return gg.Canvas(Bare(gg.ContainerCfg{Width: width, Height: 208 * k, Sizing: gg.FixedFixed, Content: []gg.View{list, At((x-30)*k, (y-30+4)*k, glass)}}))
	})
}
