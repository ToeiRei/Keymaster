// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the pictures for the empty states of rules and tags.

package tags

import (
	"fmt"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// rulePicture shows tags that lead to hosts.
func rulePicture(s *stage.Stage) gg.View {
	return s.Sketch(stage.IconRule, func(ink stage.Ink) string {
		var b strings.Builder
		for _, c := range [][2]int{{82, 72}, {82, 108}, {132, 144}} {
			fmt.Fprintf(&b, `<path d="M156 %[1]dC180 %[1]d 184 %[2]d 208 %[2]d" fill="none" stroke="%[3]s" stroke-width="2" stroke-linecap="round" stroke-dasharray="4 5"/>`, c[0], c[1], ink.Mark)
		}
		for _, y := range []float32{70, 120} {
			b.WriteString(ink.Rect(104, y, 52, 24, 12, ink.Card, `stroke="`+ink.Mark+`" stroke-width="1.5"`))
			fmt.Fprintf(&b, `<circle cx="116" cy="%g" r="3.5" fill="%s"/>`, y+12, ink.Mark)
			b.WriteString(ink.Rect(124, y+9, 22, 6, 3, ink.Line, ""))
		}
		for _, y := range []float32{60, 96, 132} {
			b.WriteString(ink.Rect(208, y, 56, 24, 6, ink.Card, `stroke="`+ink.Line+`" stroke-width="1.5"`))
			b.WriteString(ink.Rect(218, y+9, 30, 6, 3, ink.Line, ""))
		}
		return b.String()
	}, 320)
}

// tagPicture shows a few tags and the place of the next one.
func tagPicture(s *stage.Stage) gg.View {
	return s.Sketch(stage.IconTag, func(ink stage.Ink) string {
		var b strings.Builder
		chip := func(x, y, w float32) {
			b.WriteString(ink.Rect(x, y, w, 22, 11, ink.Card, `stroke="`+ink.Line+`" stroke-width="1.5"`))
			fmt.Fprintf(&b, `<circle cx="%g" cy="%g" r="3.5" fill="%s"/>`, x+11, y+11, ink.Control)
			b.WriteString(ink.Rect(x+19, y+8, w-30, 6, 3, ink.Line, ""))
		}
		chip(104, 64, 56)
		chip(168, 64, 40)
		chip(216, 64, 48)
		chip(104, 96, 40)
		chip(224, 96, 40)
		chip(104, 128, 72)
		b.WriteString(ink.Rect(152, 96, 64, 22, 11, ink.Selected, `stroke="`+ink.Mark+`" stroke-width="1.5" stroke-dasharray="5 4"`))
		fmt.Fprintf(&b, `<path d="M180 107H188M184 103V111" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round"/>`, ink.Mark)
		return b.String()
	}, 320)
}
