// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
)

// opened is a window that starts with the opening.
func opened(t *testing.T, still bool) *gg.Window {
	t.Helper()
	w := gg.NewTestWindow(t, gg.WindowCfg{Width: 400, Height: 300, OnInit: func(w *gg.Window) {
		w.SetView(func(w *gg.Window) gg.View { return Opening(w, New(w).LogoHome("home", 24, nil)) })
		// a new view forgets what was set
		Still(w, still)
		BeginOpening(w)
	}})
	w.TestRender(nil)
	return w
}

func TestOpeningEndsWithTheLogoInItsPlace(t *testing.T) {
	w := opened(t, false)
	if len(w.ResolveID("opening_logo")) != 1 || len(w.ResolveID("home")) != 0 {
		t.Fatalf("it does not open: %v", w.EffectiveIDs())
	}
	for range 200 {
		w.TestStep(logoTick)
	}
	w.TestRender(nil)
	if len(w.ResolveID("opening_logo")) != 0 || len(w.ResolveID("home")) != 1 {
		t.Fatalf("it does not end: %v", w.EffectiveIDs())
	}
	if w.HasAnimation(openings) {
		t.Fatal("something still moves")
	}
}

func TestOpeningIsNoWait(t *testing.T) {
	w := opened(t, false)
	SkipOpening(w)
	w.TestRender(nil)
	if len(w.ResolveID("home")) != 1 {
		t.Error("a key does not end it")
	}
	w = opened(t, true)
	w.TestRender(nil)
	if len(w.ResolveID("home")) != 1 {
		t.Error("it moves though nothing is to")
	}
}

func TestTheOpeningEndsAsTheLogo(t *testing.T) {
	if got := logoAt(logoDone); got.arms[1].long < logoStill.arms[1].long-.01 || got.x != logoStill.x {
		t.Errorf("the opening ends at %+v", got)
	}
}
