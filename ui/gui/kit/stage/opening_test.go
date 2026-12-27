// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that the opening is short, can be skipped, follows its
// sound and ends as the logo.

package stage

import (
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// opened is a window that starts with the opening.
func opened(t *testing.T, still bool) *gg.Window {
	t.Helper()
	w := gg.NewTestWindow(t, gg.WindowCfg{Width: 400, Height: 300, OnInit: func(w *gg.Window) {
		w.SetView(func(w *gg.Window) gg.View { return Opening(w, New(w).LogoHome("home", 24, nil)) })
		// a new view forgets what was set
		Still(w, still)
		BeginOpening(w, nil)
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
	if len(w.ResolveID("opening_logo")) != 1 {
		t.Error("a key for the window before ends it")
	}
	for range 30 {
		w.TestStep(logoTick)
	}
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

func TestTheOpeningFollowsItsSound(t *testing.T) {
	at, sounds, started := time.Duration(0), true, 0
	o := opening{sound: func() func() (time.Duration, bool) {
		started++
		return func() (time.Duration, bool) { return at, sounds }
	}}
	now := time.Now()
	step := func(gone time.Duration) float32 { now = now.Add(gone); o.tick(now); return o.ms }
	step(0)
	if step(100*time.Millisecond) != 0 {
		t.Error("it does not wait for the sound to begin")
	}
	at = 700 * time.Millisecond
	if got := step(logoTick); got != 700 {
		t.Errorf("the sound is at 700, the picture at %v", got)
	}
	sounds = false
	if got := step(logoTick); got != 716 {
		t.Errorf("without the sound it goes on to %v", got)
	}
	if started != 1 {
		t.Errorf("started %d times", started)
	}
	// a sound that never begins holds nothing up
	o, sounds, at = opening{sound: func() func() (time.Duration, bool) { return func() (time.Duration, bool) { return 0, true } }}, true, 0
	step(0)
	if step(soundLate+logoTick) == 0 {
		t.Error("it waits forever")
	}
}

func TestAPageFadesOutFromItsFirstPicture(t *testing.T) {
	w := gg.NewTestWindow(t, gg.WindowCfg{Width: 400, Height: 300, OnInit: func(w *gg.Window) {
		w.SetView(func(w *gg.Window) gg.View {
			list := gg.Column(Bare(gg.ContainerCfg{ID: "list", Width: 400, Height: 300, Sizing: gg.FixedFixed, Scrollable: true,
				Content: []gg.View{gg.Row(Bare(gg.ContainerCfg{Width: 400, Height: 900, Sizing: gg.FixedFixed}))}}))
			return gg.Canvas(Bare(gg.ContainerCfg{Width: 400, Height: 300, Sizing: gg.FixedFixed, Content: []gg.View{At(0, 0, list), At(0, 300-Below, New(w).FadeBelow("list", 400))}}))
		})
	}})
	first := w.TestRender(nil)
	if got := below(first, "list"); got != 600 {
		t.Errorf("%v are below the first picture of the list", got)
	}
}
