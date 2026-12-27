// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file finds the usable screen size on Windows, to keep the window on
// the screen.

package gui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// screenRoom is the size of the main screen without the taskbar in logical
// pixels, 0 if the system does not tell.
func screenRoom() (width, height int) {
	const getWorkArea, normalDPI = 0x30, 96
	user32 := windows.NewLazySystemDLL("user32.dll")
	var area struct{ left, top, right, bottom int32 }
	if ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(getWorkArea, 0, uintptr(unsafe.Pointer(&area)), 0); ok == 0 {
		return 0, 0
	}
	// the area is in pixels of the scale the program knows of
	dpi := normalDPI
	if p := user32.NewProc("GetDpiForSystem"); p.Find() == nil {
		if d, _, _ := p.Call(); d > 0 {
			dpi = int(d)
		}
	}
	return int(area.right-area.left) * normalDPI / dpi, int(area.bottom-area.top) * normalDPI / dpi
}
