// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the introduction that explains in three pictures how rules
// work.

package tags

import (
	"fmt"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IntroCloseID is the ID of the button that closes [Intro] for good.
const IntroCloseID = "rules_intro_close"

// introHint is the name of [Intro] among the closed hints.
const introHint = "rules_intro"

// the view box of a picture of [Intro]
const introW, introH = 176, 84

// Intro tells in three steps how rules work: tag, connect, roll out. A
// close, unless nil, gets a button.
func Intro(s *stage.Stage, width float32, close func(*gg.Window)) gg.View {
	var end gg.View
	if close != nil {
		end = s.Button(stage.Button{ID: IntroCloseID, Label: i18n.T("gui.rules.intro_close"), Kind: stage.Symbol, Icon: stage.IconCross, Do: close})
	}
	const gap = 24
	inner := width - 2*stage.Pad
	beside := inner >= 3*180+2*gap
	pictures := []func(*stage.Stage) string{tagStep, ruleStep, deployStep}
	steps := make([]gg.View, len(pictures))
	for i, draw := range pictures {
		n := strconv.Itoa(i + 1)
		title, text := i18n.T("gui.rules.intro_title_"+n), i18n.T("gui.rules.intro_text_"+n)
		words := func(room float32) gg.View {
			return stage.Column(room, 2, s.Paragraph(n+". "+title, s.Colors.Text, stage.SizeText, true, room), s.Paragraph(text, s.Muted, stage.SizeSmall, false, room))
		}
		if beside {
			each := float32(int((inner - 2*gap) / 3))
			steps[i] = stage.Column(each, 12, introPanel(s, draw(s), each), words(each))
			continue
		}
		small := min(120, inner*.35)
		steps[i] = stage.Row(inner, 16, introPanel(s, draw(s), small), words(inner-small-16))
	}
	body := stage.Column(inner, 16, steps...)
	if beside {
		body = gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(gap), VAlign: gg.VAlignTop, Content: steps}))
	}
	return gg.Column(s.Sheet(width, i18n.T("gui.rules.intro"), end, stage.Inset(width, 0, body)))
}

// introPanel is a picture in the middle of an area as wide as the words with
// it.
func introPanel(s *stage.Stage, picture string, width float32) gg.View {
	drawn := min(introW, width)
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: width, Height: introH * drawn / introW, Sizing: gg.FixedFixed, Color: s.Soft, Radius: gg.RadiusPx(8), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
		Content: []gg.View{stage.Picture(picture, introW, introH, drawn)}}))
}

// The pictures begin and end at the same x, and the tags of the first two are
// in the same places.
const introLeft, introRight = 16, 118

// thing is a box with an icon: a key, or a host.
func thing(b *strings.Builder, ink stage.Ink, icon string, x, y float32) {
	b.WriteString(ink.Rect(x, y, 34, 28, 7, ink.Card, `stroke="`+ink.Control+`" stroke-width="1.2"`))
	fmt.Fprintf(b, `<g transform="translate(%g %g) scale(.667)"><path d="%s" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></g>`, x+9, y+6, icon, ink.Mark)
}

// label is a tag in color c.
func label(b *strings.Builder, ink stage.Ink, x, y float32, c string) {
	b.WriteString(ink.Rect(x, y, 40, 16, 8, ink.Card, `stroke="`+c+`" stroke-width="1.2"`))
	fmt.Fprintf(b, `<circle cx="%g" cy="%g" r="2.800" fill="%s"/>`, x+9, y+8, c)
	b.WriteString(ink.Rect(x+16, y+6, 17, 4, 2, ink.Control, ""))
}

func tagStep(s *stage.Stage) string {
	ink, b := s.Ink(), &strings.Builder{}
	good := s.Hex(s.Good)
	thing(b, ink, stage.IconKey, introLeft+3, 15)
	label(b, ink, introLeft, 53, ink.Mark)
	thing(b, ink, stage.IconAccount, introRight+3, 15)
	label(b, ink, introRight, 53, good)
	return b.String()
}

func ruleStep(s *stage.Stage) string {
	ink, b := s.Ink(), &strings.Builder{}
	good := s.Hex(s.Good)
	fmt.Fprintf(b, `<path d="M62 42H108" stroke="%s" stroke-width="2" stroke-dasharray="4 4" stroke-linecap="round"/><path d="M104 37L110 42L104 47" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`, ink.Mark, ink.Mark)
	label(b, ink, introLeft, 34, ink.Mark)
	label(b, ink, introRight, 34, good)
	return b.String()
}

func deployStep(s *stage.Stage) string {
	ink, b := s.Ink(), &strings.Builder{}
	good := s.Hex(s.Good)
	for _, y := range []float32{20, 60} {
		fmt.Fprintf(b, `<path d="M50 40C76 40 82 %[1]g 114 %[1]g" fill="none" stroke="%[2]s" stroke-width="2" stroke-linecap="round"/>`, y, ink.Mark)
	}
	thing(b, ink, stage.IconKey, introLeft, 26)
	for _, y := range []float32{6, 46} {
		thing(b, ink, stage.IconAccount, introRight, y)
		fmt.Fprintf(b, `<circle cx="152" cy="%g" r="6.500" fill="%s"/><path d="M149 %gL151.200 %gL155 %g" fill="none" stroke="`+stage.OnFill+`" stroke-width="1.600" stroke-linecap="round" stroke-linejoin="round"/>`, y+28, good, y+28, y+30.2, y+26)
	}
	return b.String()
}
