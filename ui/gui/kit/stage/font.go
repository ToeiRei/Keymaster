// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file embeds the Geist font used for all texts and registers it.

package stage

import (
	_ "embed"

	"github.com/go-gui-org/go-glyph"
	gg "github.com/go-gui-org/go-gui/gui"
)

// geist is the font of all texts, with every weight in one file. Its license
// is beside it.
//
//go:embed geist/Geist.ttf
var geist []byte

const (
	fontFamily = "Geist"
	// boldWeight is a little less than bold, which is too loud beside plain
	// texts of the same size.
	boldWeight = 640
)

// AddFont makes the font known; call it before the window opens.
func AddFont() { gg.RegisterAppFontBytes(geist) }

// bold is t in the weight of titles.
func bold(t gg.TextStyle) gg.TextStyle {
	t = t.Bold()
	t.Features = &glyph.FontFeatures{VariationAxes: []glyph.FontAxis{{Tag: "wght", Value: boldWeight}}}
	return t
}
