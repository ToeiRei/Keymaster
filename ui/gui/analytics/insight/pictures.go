// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the pictures shown while there are no accounts or no
// activity yet.

package insight

import (
	"fmt"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// The pictures of empty places are drawn, not loaded: they follow the theme.

// window is the sketch of the app all pictures share, with content in it and
// a round symbol at its corner.
func window(s *stage.Stage, content, symbol string) gg.View {
	card, line, control, mark := s.Hex(s.Colors.Card), s.Hex(s.Colors.Line), s.Hex(s.Control), s.Hex(s.Mark)
	var b strings.Builder
	fmt.Fprintf(&b, `<rect x="16" y="48" width="288" height="112" rx="56" fill="%s"/><rect x="40" y="20" width="240" height="168" rx="12" fill="%s" stroke="%s" stroke-width="1.5"/>`, s.Hex(s.Selected), card, control)
	fmt.Fprintf(&b, `<path d="M88 20V188" stroke="%s" stroke-width="1.5"/>%s<rect x="104" y="40" width="56" height="8" rx="4" fill="%s"/>`, line, s.SketchLogo(), control)
	for i := range 5 {
		c := line
		if i == 0 {
			c = mark
		}
		fmt.Fprintf(&b, `<rect x="52" y="%d" width="24" height="6" rx="3" fill="%s"/>`, 52+16*i, c)
	}
	b.WriteString(content)
	fmt.Fprintf(&b, `<circle cx="272" cy="160" r="26" fill="%s"/><circle cx="272" cy="160" r="22" fill="%s"/><g transform="translate(261 149) scale(.917)" fill="none" stroke="`+stage.OnFill+`" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="%s"/></g>`, s.Hex(s.Back), mark, symbol)
	return stage.Picture(b.String(), 320, 208, min(260, s.Width-48))
}

// AccountsPicture stands for a database without accounts.
func AccountsPicture(s *stage.Stage) gg.View {
	line, control, mark, selected := s.Hex(s.Colors.Line), s.Hex(s.Control), s.Hex(s.Mark), s.Hex(s.Selected)
	var b strings.Builder
	for i, width := range []int{72, 54} {
		y := 60 + 36*i
		fmt.Fprintf(&b, `<rect x="104" y="%d" width="160" height="28" rx="6" fill="none" stroke="%s" stroke-width="1.5"/><circle cx="118" cy="%d" r="4" fill="%s"/><rect x="130" y="%d" width="%d" height="6" rx="3" fill="%s"/>`,
			y, line, y+14, control, y+11, width, line)
	}
	fmt.Fprintf(&b, `<rect x="104" y="132" width="160" height="28" rx="6" fill="%s" stroke="%s" stroke-width="1.5" stroke-dasharray="5 4"/><path d="M184 141v10M179 146h10" stroke="%s" stroke-width="2" stroke-linecap="round"/>`, selected, mark, mark)
	return window(s, b.String(), stage.IconAccount)
}

// ActivityPicture stands for a time in which nothing was done yet.
func ActivityPicture(s *stage.Stage) gg.View {
	var b strings.Builder
	fmt.Fprintf(&b, `<path d="M104 60V160H264" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`, s.Hex(s.Colors.Line))
	for _, bar := range [][2]int{{116, 28}, {146, 48}, {176, 36}, {206, 72}} {
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="20" height="%d" rx="4" fill="%s" stroke="%s" stroke-width="1.5" stroke-dasharray="5 4"/>`, bar[0], 160-bar[1], bar[1], s.Hex(s.Selected), s.Hex(s.Mark))
	}
	fmt.Fprintf(&b, `<path d="M126 116L156 92L186 102L216 70" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" stroke-dasharray="2 5"/>`, s.Hex(s.Control))
	return window(s, b.String(), stage.IconChart)
}
