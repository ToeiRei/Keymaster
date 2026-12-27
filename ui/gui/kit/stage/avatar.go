// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the round picture of a person from initials, a motif or an
// image.

package stage

import (
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	gg "github.com/go-gui-org/go-gui/gui"
)

// Avatar is the round picture of a person.
type Avatar struct {
	// Src is a picture of their own, as [gg.ImageCfg] takes it; it is round
	// already.
	Src string
	// Motif is one of [Motifs]; without it and Src, the initials of Name are
	// the picture.
	Motif, Name string
}

// Motifs are the pictures to choose from.
var Motifs = []string{"sunrise", "waves", "peaks", "night", "leaf", "key"}

// Initials are the first letters of the first and the last word of name.
func Initials(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) > 2 {
		words = []string{words[0], words[len(words)-1]}
	}
	var out strings.Builder
	for _, word := range words {
		r, _ := utf8.DecodeRuneInString(word)
		out.WriteRune(unicode.ToUpper(r))
	}
	return out.String()
}

// Avatar draws a, size wide and high.
func (s *Stage) Avatar(a Avatar, size float32) gg.View {
	if a.Src != "" {
		return gg.Image(gg.ImageCfg{Src: a.Src, Width: size, Height: size, A11YCfg: gg.A11YCfg{A11YLabel: a.Name}})
	}
	if d := motif(a.Motif); d != "" {
		return Picture(d, 64, 64, size)
	}
	face := s.icon(IconUser, size*.55, 1.6, s.Accent)
	if letters := Initials(a.Name); letters != "" {
		face = s.Text(letters, s.Accent, float32(int(size*.4)), true)
	}
	return gg.Row(Bare(gg.ContainerCfg{Width: size, Height: size, Sizing: gg.FixedFixed, Color: s.Selected, Radius: gg.RadiusPx(size / 2), HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: []gg.View{face}}))
}

// motif is the drawing of a motif in a circle of 64 units; nothing is cut
// off, as all shapes end at the circle.
func motif(name string) string {
	base := func(c string) string { return `<circle cx="32" cy="32" r="32" fill="` + c + `"/>` }
	// ground is what is below y, with a wave of bend on top
	ground := func(y, bend float64, c string) string {
		half := math.Sqrt(32*32 - (y-32)*(y-32))
		big := 0
		if y < 32 {
			big = 1
		}
		return fmt.Sprintf(`<path d="M%.2f %.2fQ%.2f %.2f 32 %.2fT%.2f %.2fA32 32 0 %d 1 %.2f %.2fZ" fill="%s"/>`, 32-half, y, 32-half/2, y-bend, y, 32+half, y, big, 32-half, y, c)
	}
	switch name {
	case "sunrise":
		return base("#f7c98b") + `<circle cx="32" cy="35" r="11" fill="#fff3dc"/>` + ground(38, 0, "#ee8d6b") + ground(46, 3, "#c55a6e") + ground(54, -2, "#7d3f70")
	case "waves":
		return base("#cdeaf5") + `<circle cx="43" cy="19" r="6" fill="#ffffff"/>` + ground(32, 6, "#7cc4df") + ground(41, -6, "#3c93c4") + ground(50, 5, "#1f5c96")
	case "peaks":
		return base("#d6dff2") + `<path d="M9 46L25 21L36 38L42 30L55 46Z" fill="#7f93bd"/><path d="M25 21L30 29L26 32L23 29L19.500 30Z" fill="#ffffff"/>` + ground(45, 2, "#465f92") + ground(53, -2, "#2c3f68")
	case "night":
		return base("#26305f") + `<path d="M39 13A12 12 0 1 0 49 31A10 10 0 0 1 39 13Z" fill="#f6e7b8"/><circle cx="17" cy="20" r="1.5" fill="#ffffff"/><circle cx="24" cy="32" r="1.2" fill="#ffffff"/><circle cx="26" cy="12" r="1.2" fill="#ffffff"/><circle cx="12" cy="32" r="1.2" fill="#ffffff"/>` + ground(46, 4, "#18204a") + ground(54, -2, "#0f1535")
	case "leaf":
		return base("#dcefd9") + `<path d="M18 46C14 26 28 15 48 16C50 36 38 50 18 46Z" fill="#5fa86a"/><path d="M14 51C22 40 30 32 40 25" fill="none" stroke="#2f6b45" stroke-width="2.5" stroke-linecap="round"/>`
	case "key":
		return base("#6a5bd0") + `<circle cx="25" cy="25" r="9" fill="none" stroke="#ffffff" stroke-width="4"/><path d="M31.500 31.500L47 47M40 40L45 35" fill="none" stroke="#ffffff" stroke-width="4" stroke-linecap="round"/>`
	}
	return ""
}
