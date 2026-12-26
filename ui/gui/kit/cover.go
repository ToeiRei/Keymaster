// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// covers holds the page over the window; go-gui drops it with the window.
const covers = "kit.cover"

// Cover shows p in place of everything else in the window until [Uncover],
// for a task that deserves the whole of it. The window's view has to ask
// [Covered] first.
func Cover(w *gg.Window, p Page) {
	gg.StateMap[string, Page](w, covers, 1).Set(covers, p)
	w.InvalidateLayout()
}

// Uncover shows the window again.
func Uncover(w *gg.Window) {
	if m := gg.StateMapRead[string, Page](w, covers); m != nil {
		m.Delete(covers)
	}
	w.InvalidateLayout()
}

// Covered is the page covering the window, nil if none does.
func Covered(w *gg.Window) Page {
	m := gg.StateMapRead[string, Page](w, covers)
	if m == nil {
		return nil
	}
	p, _ := m.Get(covers)
	return p
}
