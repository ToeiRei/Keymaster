// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file lets a task page cover the whole window and be left again.

package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// covers holds the page over the window; go-gui drops it with the window.
const covers = "kit.cover"

// escaper is a covering page Esc leads back from, a step or out of it.
type escaper interface {
	// Escape does what the way back of the step does, if there is one now.
	Escape(*gg.Window)
}

// Cover shows p in place of everything else in the window until [Uncover],
// for a task that deserves the whole of it. The window's view has to ask
// [Covered] first. A method Escape(*gg.Window) of p runs on Esc wherever the
// focus is, unless a menu, a list or a dialog is open: that closes first.
func Cover(w *gg.Window, p Page) {
	// once per window; a second registration is refused
	_ = w.RegisterCommand(gg.Command{
		ID:       covers + ".escape",
		Shortcut: gg.Shortcut{Key: gg.KeyEscape},
		CanExecute: func(w *gg.Window) bool {
			_, ok := Covered(w).(escaper)
			return ok && !w.DialogIsVisible()
		},
		Execute: func(_ *gg.Event, w *gg.Window) {
			if stage.PopupOpen(w) {
				stage.ClosePopups(w)
			} else if p, ok := Covered(w).(escaper); ok {
				p.Escape(w)
			}
		},
	})
	stage.HideSecrets(w)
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

// arrived tells how far the window has come from its pages to what covers
// them.
const arrived = "kit.cover.arrived"

// Arriving is v, the whole of the window, on its way in when a page was
// covered or uncovered: what covers it comes forward, and the page behind
// it settles back into its place.
func Arriving(w *gg.Window, v gg.View) gg.View {
	c := stage.Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{v}})
	if Covered(w) != nil {
		stage.Enter(&c, stage.Move(w, arrived, 1, stage.Gone), 12, .98)
	} else {
		stage.Enter(&c, 1-stage.Move(w, arrived, 0, stage.Gone), 0, 1.02)
	}
	return gg.Row(c)
}
