// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build darwin && arm64

// This file places, fades and adjusts the system's window buttons on macOS.

package gui

import (
	"github.com/ebitengine/purego/objc"
)

// lights are the system's buttons to close, minimize and zoom a window.
func lights(window objc.ID) (all []objc.ID) {
	for button := range uint(3) {
		if b := window.Send(objc.RegisterName("standardWindowButton:"), button); b != 0 {
			all = append(all, b)
		}
	}
	return all
}

// windows are those of the program.
func windows() (all []objc.ID) {
	list := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication")).Send(objc.RegisterName("windows"))
	for i := range objc.Send[uint](list, objc.RegisterName("count")) {
		all = append(all, list.Send(objc.RegisterName("objectAtIndex:"), i))
	}
	return all
}

// showButtons shows the buttons of the window as far as alpha says.
func showButtons(alpha float32) {
	for _, window := range windows() {
		for _, b := range lights(window) {
			b.Send(objc.RegisterName("setAlphaValue:"), float64(alpha))
		}
	}
}

type (
	point struct{ X, Y float64 }
	rect  struct{ X, Y, W, H float64 }
)

// keepSize has the system no longer zoom the window on a double click where it
// would have its title bar. It does so wherever one clicks up there, also on a
// button of ours; the free parts of the title bar do it themselves.
func keepSize(window objc.ID) {
	list := window.Send(objc.RegisterName("contentView")).Send(objc.RegisterName("superview")).Send(objc.RegisterName("gestureRecognizers"))
	for i := range objc.Send[uint](list, objc.RegisterName("count")) {
		g := list.Send(objc.RegisterName("objectAtIndex:"), i)
		if objc.Send[objc.SEL](g, objc.RegisterName("action")) == objc.RegisterName("_handleTitledFrameDoubleClickGesture:") && objc.Send[bool](g, objc.RegisterName("isEnabled")) {
			g.Send(objc.RegisterName("setEnabled:"), false)
		}
	}
}

// lightsLeft is the room left of the buttons.
const lightsLeft = 16

// placeButtons moves the buttons of the window into the middle of a title bar
// as high as height, which is higher than that of the system, and tells where
// they end. The system puts them back when it lays out the window, so it is
// called for each picture.
func placeButtons(height float32) float32 {
	const fullContent, titleHidden = 1 << 15, 1
	end := 0.0
	for _, window := range windows() {
		if objc.Send[uint](window, objc.RegisterName("styleMask"))&fullContent == 0 || objc.Send[int](window, objc.RegisterName("titleVisibility")) != titleHidden {
			continue // a dialog of the system
		}
		keepSize(window)
		all, first := lights(window), 0.0
		if len(all) > 0 {
			// what the system still has to lay out would undo this later
			all[0].Send(objc.RegisterName("superview")).Send(objc.RegisterName("layoutSubtreeIfNeeded"))
		}
		moved := false
		for i, b := range all {
			f := objc.Send[rect](b, objc.RegisterName("frame"))
			if i == 0 {
				first = f.X
			}
			around := objc.Send[rect](b.Send(objc.RegisterName("superview")), objc.RegisterName("frame"))
			to := point{f.X - first + lightsLeft, around.H - (float64(height)+f.H)/2}
			if to != (point{f.X, f.Y}) {
				b.Send(objc.RegisterName("setFrameOrigin:"), to)
				moved = true
			}
			end = max(end, to.X+f.W)
		}
		if moved {
			// the frame of the window keeps where the pointer is over them, and
			// has only a method of its own to look again
			frame, look := window.Send(objc.RegisterName("contentView")).Send(objc.RegisterName("superview")), objc.RegisterName("_updateMouseTracking")
			if objc.Send[bool](frame, objc.RegisterName("respondsToSelector:"), look) {
				frame.Send(look)
			}
		}
	}
	return float32(end)
}
