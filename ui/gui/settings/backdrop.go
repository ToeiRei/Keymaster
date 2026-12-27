// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows the background patterns to pick from in the settings.

package settings

import (
	"cmp"
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// noBackdrop stands for the pattern "" in the ID of its tile.
const noBackdrop = "none"

// backdrops are the patterns to pick from, each shown as it will be.
func (p *Page) backdrops(s *stage.Stage, width float32) gg.View {
	const least, height = 132, 72
	patterns := p.prefs.patterns()
	per := max(2, min(len(patterns)/2, int((width+tileGap)/(least+tileGap))))
	each := float32(int((width - float32(per-1)*tileGap) / float32(per)))
	var rows []gg.View
	for names := range slices.Chunk(patterns, per) {
		var row []gg.View
		for _, name := range names {
			key := cmp.Or(name, noBackdrop)
			row = append(row, p.choice(s, choice{id: stage.ChoiceID(BackdropID, key), label: i18n.T("gui.backdrop_" + key), on: p.prefs.Background == name,
				picture: s.BackdropPreview(name, each-2*tilePad, height), width: each, height: height, pick: func() { p.prefs.Background = name }}))
		}
		rows = append(rows, stage.Row(width, tileGap, row...))
	}
	return stage.Column(width, tileGap, rows...)
}
