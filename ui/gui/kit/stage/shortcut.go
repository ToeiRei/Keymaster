// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file draws keyboard keys in texts and tooltips that name shortcuts.

package stage

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// signs are the keys that are drawn: fonts have them at heights of their own,
// if at all.
var signs = map[rune]string{
	'⌘': "M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3",
	'←': "M19 12H5 M11 18l-6-6 6-6",
	'→': "M5 12h14 M13 6l6 6-6 6",
	'↑': "M12 19V5 M6 11l6-6 6 6",
	'↓': "M12 5v14 M6 13l6 6 6-6",
}

// Key is a key of the keyboard or some pressed together, such as "⌘S", in a
// text about shortcuts.
func (s *Stage) Key(text string) gg.View {
	return s.key(text, 24, 7)
}

func (s *Stage) key(text string, height, pad float32) gg.View {
	var views []gg.View
	word := ""
	flush := func() {
		if word != "" {
			views = append(views, s.Text(word, s.Colors.Text, SizeSmall, false))
			word = ""
		}
	}
	for _, r := range text {
		if d, ok := signs[r]; ok {
			flush()
			views = append(views, s.icon(d, 13, 2, s.Colors.Text))
			continue
		}
		word += string(r)
	}
	flush()
	return gg.Row(gg.ContainerCfg{Height: height, MinWidth: height, Sizing: gg.FitFixed, Color: s.Soft, ColorBorder: s.Field, SizeBorder: gg.BorderPx(.5), Radius: gg.RadiusPx(ItemRadius), Padding: gg.PadVH(0, pad), Spacing: gg.SpacingPx(3),
		HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle, Content: views})
}

// HintKeys is [Stage.Hint] with the shortcut keys behind text, which may be
// empty.
func (s *Stage) HintKeys(id, text, keys string, v gg.View) gg.View {
	if keys == "" {
		return s.Hint(id, text, v)
	}
	said, views := keys, []gg.View{s.key(keys, 20, 5)}
	if text != "" {
		said = text + ", " + keys
		views = append([]gg.View{s.Text(text, s.Colors.Text, SizeSmall, false)}, views...)
	}
	return hint{id: id, v: tooltip(s.W, id, said, v), says: Row(0, 8, views...)}
}
