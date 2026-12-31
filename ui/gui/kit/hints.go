// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file remembers which hints the user has closed for good.

package kit

import gg "github.com/go-gui-org/go-gui/gui"

// Hints remembers which hints the user has closed for good.
type Hints struct {
	Hidden func(name string) bool
	Hide   func(w *gg.Window, name string)
}

const hints = "kit.hints"

// UseHints makes h the memory of w; the window's view calls it each frame.
func UseHints(w *gg.Window, h Hints) {
	gg.StateMap[string, Hints](w, hints, 1).Set(hints, h)
}

// HintHidden tells whether the hint name was closed.
func HintHidden(w *gg.Window, name string) bool {
	h := hintsOf(w)
	return h.Hidden != nil && h.Hidden(name)
}

// HideHint closes the hint name for good.
func HideHint(w *gg.Window, name string) {
	if h := hintsOf(w); h.Hide != nil {
		h.Hide(w, name)
	}
}

func hintsOf(w *gg.Window) (h Hints) {
	if m := gg.StateMapRead[string, Hints](w, hints); m != nil {
		h, _ = m.Get(hints)
	}
	return h
}
