// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the line below a list that turns its pages.

package stage

import gg "github.com/go-gui-org/go-gui/gui"

// Turn is a button of a [Pager]; without Do there is no such page.
type Turn struct {
	ID, Label string
	Do        func(*gg.Window)
}

// Pager is what a [Stage.Pager] shows. Last stays empty where nobody knows
// which page that is.
type Pager struct {
	Text                    string
	First, Back, Next, Last Turn
}

// Pager is the line below a list that has pages: what is shown, between the
// ways to other pages. Its buttons stay where they are, so that one can click
// on.
func (s *Stage) Pager(room float32, p Pager) gg.View {
	button := func(t Turn, icon string) gg.View {
		if t.ID == "" {
			// as wide as a button, so that the text is in the middle
			return gg.Row(Bare(gg.ContainerCfg{Width: 32}))
		}
		return s.Button(Button{ID: t.ID, Kind: Symbol, Icon: icon, Label: t.Label, Do: t.Do})
	}
	width := max(168, s.TextWidth(p.Text, SizeSmall, false)+16)
	text := gg.Row(Bare(gg.ContainerCfg{Width: width, Sizing: gg.FixedFit, HAlign: gg.HAlignCenter, Content: []gg.View{s.Text(p.Text, s.Muted, SizeSmall, false)}}))
	return gg.Row(Bare(gg.ContainerCfg{Width: room, Height: 32, Sizing: gg.FixedFixed, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(4),
		Content: []gg.View{button(p.First, IconFirst), button(p.Back, IconLeft), text, button(p.Next, IconRight), button(p.Last, IconLast)}}))
}
