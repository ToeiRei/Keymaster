// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file marks the focused control only while the window is used with the
// keyboard.

package stage

import (
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
)

// byKeys tells whether a window is used with the keyboard right now. As in
// a browser, only then the control with the focus is marked; fields to type
// in always are.
const byKeys = "stage.by_keys"

// WatchKeys has to be called once for each window, for [Focused].
func WatchKeys(w *gg.Window) {
	for i, k := range []gg.Shortcut{{Key: gg.KeyTab}, {Key: gg.KeyTab, Modifiers: gg.ModShift},
		{Key: gg.KeyUp}, {Key: gg.KeyDown}, {Key: gg.KeyLeft}, {Key: gg.KeyRight}, {Key: gg.KeyHome}, {Key: gg.KeyEnd}} {
		// a command that never can run only sees the key
		_ = w.RegisterCommand(gg.Command{ID: byKeys + strconv.Itoa(i), Shortcut: k, Global: true, Execute: func(*gg.Event, *gg.Window) {},
			CanExecute: func(w *gg.Window) bool {
				gg.StateMap[string, bool](w, byKeys, 1).Set(byKeys, true)
				press(w, watchedArrows[k.Key])
				return false
			}})
	}
}

func usesKeys(w *gg.Window) bool {
	m := gg.StateMapRead[string, bool](w, byKeys)
	if m == nil {
		return false
	}
	on, _ := m.Get(byKeys)
	return on
}

// Focused reports whether to mark the control path as the one with the focus.
func Focused(w *gg.Window, path string) bool { return w.IsFocus(path) && usesKeys(w) }

// Pointed is the content v of a window or dialog; the pointer ends the marks
// of [Focused] there.
func Pointed(w *gg.Window, v gg.View) gg.View {
	if !usesKeys(w) {
		return v
	}
	width, height := w.WindowSize()
	off := func(ctx gg.EventCtx) {
		gg.StateMap[string, bool](ctx.Window, byKeys, 1).Set(byKeys, false)
		ctx.Window.InvalidateLayout()
	}
	return gg.Row(Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{v,
		gg.Row(Bare(gg.ContainerCfg{Float: true, FloatAnchor: gg.FloatTopLeft, FloatTieOff: gg.FloatTopLeft, Width: float32(width), Height: float32(height), Sizing: gg.FixedFixed, Radius: gg.NoRadius,
			OnMouseDown: off, OnMouseMove: off}))}}))
}
