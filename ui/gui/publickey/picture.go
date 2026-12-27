// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws the picture shown while there are no public keys.

package publickey

import (
	"fmt"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// blankPicture shows where the first key goes.
func blankPicture(s *stage.Stage) gg.View {
	return s.Sketch(stage.IconKey, func(ink stage.Ink) string {
		return ink.Rect(104, 60, 160, 72, 8, ink.Selected, `stroke="`+ink.Mark+`" stroke-width="1.5" stroke-dasharray="5 4"`) +
			fmt.Sprintf(`<circle cx="154" cy="96" r="15" fill="none" stroke="%[1]s" stroke-width="2.5"/><circle cx="154" cy="96" r="4" fill="%[1]s"/>`+
				`<path d="M169 96H214M204 96V106M192 96V103" fill="none" stroke="%[1]s" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/>`, ink.Mark) +
			ink.Rect(104, 144, 96, 6, 3, ink.Line, "") + ink.Rect(104, 156, 64, 6, 3, ink.Line, "")
	}, 320)
}
