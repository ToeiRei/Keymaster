// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package theme

import (
	"slices"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestColorChipReadable(t *testing.T) {
	for _, th := range Builtin() {
		for _, dark := range []bool{false, true} {
			p := th.Palette(dark)
			st := NewStyles(p)
			for _, name := range slices.Concat(HueNames, []string{"#ffffff", "#000000", "#3b82f6"}) {
				chip := st.ColorChip(name)
				bg, fg := chip.GetBackground(), chip.GetForeground()
				if bg == nil || fg == nil {
					t.Fatalf("%s (dark=%v) %s: no colors", th.Name, dark, name)
				}
				// the better of the two text colors, never the worse
				other := p.Text
				if fg == p.Text {
					other = p.AccentText
				}
				if contrast(bg, fg) < contrast(bg, other) {
					t.Errorf("%s (dark=%v) %s: picked the less readable text", th.Name, dark, name)
				}
			}
		}
	}
}

func TestColorChipHex(t *testing.T) {
	st := NewStyles(Mono.Palette(true))
	if bg := st.ColorChip("#ff8800").GetBackground(); bg != lipgloss.Color("#ff8800") {
		t.Fatalf("hex background %v", bg)
	}
	for _, name := range []string{"", "nope", "#fff", "#gggggg"} {
		if got, want := st.ColorChip(name).Render("x"), st.Chip.Render("x"); got != want {
			t.Errorf("%q should fall back to the plain chip", name)
		}
	}
}
