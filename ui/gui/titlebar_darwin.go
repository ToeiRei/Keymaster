// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build darwin && arm64

package gui

import (
	"github.com/ebitengine/purego/objc"
)

// showButtons shows the system's buttons to close, minimize and zoom the
// window as far as alpha says.
func showButtons(alpha float32) {
	windows := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication")).Send(objc.RegisterName("windows"))
	for i := range objc.Send[uint](windows, objc.RegisterName("count")) {
		window := windows.Send(objc.RegisterName("objectAtIndex:"), i)
		for button := range uint(3) {
			if b := window.Send(objc.RegisterName("standardWindowButton:"), button); b != 0 {
				b.Send(objc.RegisterName("setAlphaValue:"), float64(alpha))
			}
		}
	}
}
