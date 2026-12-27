// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tracks how much width a page has to draw in.

package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// rooms holds the width a page may use; go-gui drops it with the window.
const rooms = "kit.room"

// Room is the width there is for what a page draws now. Lists and forms
// size themselves by it. Ask while building a view, not in a deferred one.
func Room(w *gg.Window) float32 {
	if m := gg.StateMapRead[string, float32](w, rooms); m != nil {
		if r, ok := m.Get(rooms); ok {
			return r
		}
	}
	ww, _ := w.WindowSize()
	return float32(ww) - 2*Margin
}

// Within builds a view that has room.
func Within(w *gg.Window, room float32, build func() gg.View) gg.View {
	m := gg.StateMap[string, float32](w, rooms, 1)
	before, had := m.Get(rooms)
	m.Set(rooms, room)
	defer func() {
		if had {
			m.Set(rooms, before)
		} else {
			m.Delete(rooms)
		}
	}()
	return build()
}
