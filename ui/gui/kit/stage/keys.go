// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file lets keyboard shortcuts press the save button, move the focus or
// open menus of controls.

package stage

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

const (
	// typing holds the field that had the focus when it was drawn last
	typing = "stage.typing"
	// saving holds the button that [PressSave] presses
	saving = "stage.saving"
)

// Typing reports whether the focus is in an [Input].
func Typing(w *gg.Window) bool {
	m := gg.StateMapRead[string, string](w, typing)
	if m == nil {
		return false
	}
	path, ok := m.Get(typing)
	return ok && path != "" && w.IsFocus(path)
}

// FreshSave forgets the button [PressSave] presses. A window or dialog calls it
// before its content is drawn, so only the button in front is pressed.
func FreshSave(w *gg.Window) {
	if m := gg.StateMapRead[string, func(*gg.Window)](w, saving); m != nil {
		m.Delete(saving)
	}
}

// HoldSave takes the button [PressSave] presses now and gives back what makes
// it that button again. It is for what is drawn in between, which only looks
// as if it could be used.
func HoldSave(w *gg.Window) (release func(*gg.Window)) {
	var do func(*gg.Window)
	if m := gg.StateMapRead[string, func(*gg.Window)](w, saving); m != nil {
		do, _ = m.Get(saving)
	}
	return func(w *gg.Window) {
		FreshSave(w)
		if do != nil {
			gg.StateMap[string, func(*gg.Window)](w, saving, 1).Set(saving, do)
		}
	}
}

// PressSave does what the button with Saves does, and reports whether there is
// one now.
func PressSave(w *gg.Window) bool {
	m := gg.StateMapRead[string, func(*gg.Window)](w, saving)
	if m == nil {
		return false
	}
	do, ok := m.Get(saving)
	if ok {
		do(w)
	}
	return ok
}

// SpotIn is where the control path was drawn last, taken as width by height.
func SpotIn(w *gg.Window, path string, width, height float32) (Spot, bool) {
	x, y, ok := w.LocalToWindow(path, 0, 0)
	return Spot{X: x, Y: y, Width: width, Height: height}, ok
}

// PathOf is the path of the control id that is shown now, "" if it is not.
func PathOf(w *gg.Window, id string) string {
	if paths := w.ResolveID(id); len(paths) > 0 {
		return paths[0]
	}
	return ""
}

// FocusOn gives the control id the focus, as the keyboard does, and reports
// whether it is shown.
func FocusOn(w *gg.Window, id string) bool {
	path := PathOf(w, id)
	if path == "" {
		return false
	}
	gg.StateMap[string, bool](w, byKeys, 1).Set(byKeys, true)
	w.SetFocus(path)
	w.InvalidateLayout()
	return true
}

// OpenMenuOf opens the menu items of the button id with the dots, and reports
// whether the button is shown.
func OpenMenuOf(w *gg.Window, id string, items []Item) bool {
	path := PathOf(w, id)
	at, ok := SpotIn(w, path, controlHeight, controlHeight)
	if ok {
		OpenMenu(w, path, at, items)
	}
	return ok
}

// OpenDisplay opens what the [Stage.DisplayButton] id opens, and reports
// whether the button is shown.
func OpenDisplay(w *gg.Window, id string, display func() Display) bool {
	path := PathOf(w, id)
	at, ok := SpotIn(w, path, controlHeight, controlHeight)
	if ok {
		openPopup(w, popup{path: path, spot: at, display: display})
	}
	return ok
}
