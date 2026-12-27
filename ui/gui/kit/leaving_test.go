// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that a closed dialog only fades as a picture and does not
// move.

package kit_test

import (
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func TestAClosedDialogIsOnlyAPictureThatFades(t *testing.T) {
	page, yes := 0, 0
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		// as large as the window, so that it is under all of the dialog
		return kit.Leaving(w, gg.Row(gg.ContainerCfg{ID: "page", Sizing: gg.FillFill, OnClick: func(ctx gg.EventCtx) { page++; ctx.Consume() }}))
	})
	w.TestRender(nil)
	kit.Confirm(w, "Title", "Body", func(*gg.Window) { yes++ })
	w.TestRender(nil)
	button, ok := w.TestRender(nil).FindByID(kittest.ID(t, w, kit.YesID))
	if !ok {
		t.Fatal("no dialog")
	}
	at := *button.Shape
	stage.Still(w, false)
	kittest.Click(t, w, kit.YesID)
	w.TestRender(nil)
	if yes != 1 || w.DialogIsVisible() || !kittest.Shown(w, kit.YesID) {
		t.Fatalf("answered %d times, open %v, picture %v", yes, w.DialogIsVisible(), kittest.Shown(w, kit.YesID))
	}

	// a click where the button was is one on the page
	for _, kind := range []gg.EventType{gg.EventMouseDown, gg.EventMouseUp} {
		w.EventFn(&gg.Event{Type: kind, MouseX: at.X + at.Width/2, MouseY: at.Y + at.Height/2})
	}
	if yes != 1 || page != 1 {
		t.Fatalf("answered %d times, %d clicks on the page", yes, page)
	}
	for end := time.Now().Add(5 * time.Second); kittest.Shown(w, kit.YesID); {
		if time.Now().After(end) {
			t.Fatal("the picture stays")
		}
		time.Sleep(5 * time.Millisecond)
		w.FrameFn()
		w.TestRender(nil)
	}
}

// What is seen of a dialog must not move when it is closed, wherever the
// title bar is drawn and however far its content is scrolled.
func TestAClosedDialogStaysInItsPlace(t *testing.T) {
	for _, bar := range []bool{false, true} {
		w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
			return kit.Leaving(w, gg.Row(gg.ContainerCfg{ID: "page", Sizing: gg.FillFill}))
		})
		if bar {
			w.Config.Decorations = gg.DecorationHiddenTitlebar
		}
		w.TestRender(nil)
		kit.Confirm(w, "Title", "Body", func(*gg.Window) {})
		w.TestRender(nil)
		place := func() [4]float32 {
			l, ok := w.TestRender(nil).FindByID(kittest.ID(t, w, kit.YesID))
			if !ok {
				t.Fatal("no dialog")
			}
			return [4]float32{l.Shape.X, l.Shape.Y, l.Shape.Width, l.Shape.Height}
		}
		before := place()
		stage.Still(w, false)
		kittest.Click(t, w, kit.YesID)
		if after := place(); after != before {
			t.Errorf("title bar %v: from %v to %v", bar, before, after)
		}
	}
}

// A secret one looked at is masked again when a dialog opens the next time.
func TestASecretIsMaskedAgainInTheNextDialog(t *testing.T) {
	w := kittest.Window(t, nil, func(*gg.Window) gg.View { return gg.Row(gg.ContainerCfg{ID: "page", Sizing: gg.FillFill}) })
	// eye is the icon of the button, which is another one while it is shown
	eye := func() string {
		l, ok := w.TestRender(nil).FindByID(kittest.ID(t, w, "secret_show"))
		if !ok {
			t.Fatal("no eye")
		}
		return resources(l)
	}
	open := func() string {
		kit.Dialog(w, gg.DialogCfg{Title: "Title", Width: 400, FocusID: "secret", CustomView: func(w *gg.Window) gg.View {
			return stage.New(w).Input(stage.Input{ID: "secret", Value: "x", Masked: true, Change: func(*gg.Window, string) {}})
		}}, nil)
		w.TestRender(nil)
		return eye()
	}
	masked := open()
	kittest.Click(t, w, "secret_show")
	w.TestRender(nil)
	if masked == "" || eye() == masked {
		t.Fatal("the eye does nothing")
	}
	w.DialogDismiss()
	w.TestRender(nil)
	if open() != masked {
		t.Fatal("still shown in the next dialog")
	}
}

func resources(l *gg.Layout) string {
	out := l.Shape.Resource
	for i := range l.Children {
		out += resources(&l.Children[i])
	}
	return out
}
