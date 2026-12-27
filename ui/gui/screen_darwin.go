// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build darwin && arm64

// This file finds the usable screen size on macOS, to keep the window on the
// screen.

package gui

import (
	"github.com/ebitengine/purego/objc"
)

// screenRoom is the size of the screen a window opens on without the menu bar
// and the Dock, 0 if there is none.
func screenRoom() (width, height int) {
	screen := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("mainScreen"))
	if screen == 0 {
		return 0, 0
	}
	room := objc.Send[rect](screen, objc.RegisterName("visibleFrame"))
	return int(room.W), int(room.H)
}
