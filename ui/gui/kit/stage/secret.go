// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file watches for the secret key sequence that unlocks the hidden
// pattern.

package stage

import gg "github.com/go-gui-org/go-gui/gui"

const secret = "stage.secret"

// secretKeys are the keys to press for [Glyphs], one after the other.
var secretKeys = []rune("↑↑↓↓←→←→ba")

// watchedArrows are the arrows [WatchKeys] sees, also where a control uses
// them.
var watchedArrows = map[gg.KeyCode]rune{gg.KeyUp: '↑', gg.KeyDown: '↓', gg.KeyLeft: '←', gg.KeyRight: '→'}

// Unlocks takes a character typed outside of a field. It is part of the
// secret keys, so no shortcut, if the arrows before it were pressed; done
// tells that it was the last one.
func Unlocks(w *gg.Window, r rune) (part, done bool) {
	n := press(w, r)
	return n > 0, n == len(secretKeys)
}

// press is how many of the secret keys are pressed with r.
func press(w *gg.Window, r rune) int {
	m := gg.StateMap[string, int](w, secret, 1)
	n, _ := m.Get(secret)
	switch {
	case n < len(secretKeys) && r == secretKeys[n]:
		n++
	case r == secretKeys[0]:
		// a third time at the start is no mistake, later it is a new start
		if n != 2 {
			n = 1
		}
	default:
		n = 0
	}
	m.Set(secret, n%len(secretKeys))
	return n
}
