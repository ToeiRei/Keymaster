// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file fades out a dialog after it was closed instead of removing it at
// once.

package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// leaving keeps how the open dialog is drawn, as far as p says, for when it
// is closed.
const leaving = "kit.dialog.leaving"

type drawn func(w *gg.Window, p float32) gg.View

func leavingOf(w *gg.Window) *gg.BoundedMap[string, drawn] {
	return gg.StateMap[string, drawn](w, leaving, 1)
}

// Leaving is v, the whole of the window, below the dialog that was just
// closed while that fades out. It is only a picture then: it is closed
// already, and every click goes to v. It only fades: writing that shrinks by
// parts of a pixel trembles. What waited for it with [WhenFree] comes next.
func Leaving(w *gg.Window, v gg.View) gg.View {
	whatWaits(w)
	draw, ok := leavingOf(w).Get(leaving)
	if !ok || w.DialogIsVisible() {
		return v
	}
	p := stage.Move(w, entered, 0, stage.Gone)
	if p <= 0 {
		leavingOf(w).Delete(leaving)
		return v
	}
	ww, wh := w.WindowSize()
	release := func(*gg.Window) {}
	picture := gg.ViewFunc(func(w *gg.Window) gg.View {
		release = stage.HoldSave(w)
		return gg.Row(stage.Bare(gg.ContainerCfg{Width: float32(ww), Height: float32(wh), Sizing: gg.FixedFixed, Radius: gg.NoRadius, Disabled: true,
			// go-gui passes over all that is in what is disabled; the look of
			// that is only wanted for the parts
			AmendLayout: func(ctx gg.EventCtx) { enabledLook(ctx.Layout) }, Content: []gg.View{draw(w, p)}}))
	})
	// built after the picture: its button to save is none
	after := gg.ViewFunc(func(w *gg.Window) gg.View {
		release(w)
		return gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FixedFixed}))
	})
	layer := gg.Row(stage.Bare(gg.ContainerCfg{Float: true, FloatAnchor: gg.FloatTopLeft, FloatTieOff: gg.FloatTopLeft, Width: float32(ww), Height: float32(wh), Sizing: gg.FixedFixed, Radius: gg.NoRadius,
		Content: []gg.View{picture, after}}))
	return gg.Row(stage.Bare(gg.ContainerCfg{Sizing: gg.FillFill, Spacing: gg.NoSpacing, Radius: gg.NoRadius, Content: []gg.View{v, layer}}))
}

func enabledLook(l *gg.Layout) {
	for i := range l.Children {
		if s := l.Children[i].Shape; s != nil {
			s.Disabled = false
		}
		enabledLook(&l.Children[i])
	}
}
