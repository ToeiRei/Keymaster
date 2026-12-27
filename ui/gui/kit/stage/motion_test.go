// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that animations glide, end fully and stay still when motion
// is off.

package stage

import (
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

// moving is a window in which things move.
func moving(t *testing.T) *gg.Window {
	t.Helper()
	w := gg.NewTestWindow(t, gg.WindowCfg{Width: 300, Height: 200, OnInit: func(w *gg.Window) {
		w.SetView(func(*gg.Window) gg.View { return gg.Column(gg.ContainerCfg{}) })
	}})
	w.TestRender(nil)
	return w
}

func TestMoveGlidesFromWhereItIs(t *testing.T) {
	w := moving(t)
	if got := Move(w, "a", 3, Swift); got != 3 {
		t.Fatalf("the first time it is at %v, not there", got)
	}
	Move(w, "a", 5, Swift)
	w.TestStep(Swift / 2)
	half := Move(w, "a", 5, Swift)
	if half <= 3 || half >= 5 {
		t.Fatalf("half way at %v", half)
	}
	if back := Move(w, "a", 3, Swift); back != half {
		t.Fatalf("turning round it jumps from %v to %v", half, back)
	}
	for range 30 {
		w.TestStep(16 * time.Millisecond)
	}
	if got := Move(w, "a", 3, Swift); got != 3 {
		t.Fatalf("ends at %v", got)
	}
}

// A page that takes long to draw is not to swallow the motion that leads to it.
func TestALongFrameDoesNotEndAMotion(t *testing.T) {
	w := moving(t)
	Begin(w, "a")
	Move(w, "a", 1, Swift)
	w.TestStep(3 * Swift)
	if got := Move(w, "a", 1, Swift); got <= 0 || got >= 1 {
		t.Fatalf("at %v after a long frame", got)
	}
	for range 15 {
		w.TestStep(16 * time.Millisecond)
	}
	if got := Move(w, "a", 1, Swift); got != 1 || w.HasAnimation("motion:a") {
		t.Fatalf("ends at %v, still moving %v", got, w.HasAnimation("motion:a"))
	}
}

func TestNothingMovesWhenStill(t *testing.T) {
	w := moving(t)
	Still(w, true)
	Begin(w, "a")
	Move(w, "a", 1, Swift)
	if got := Move(w, "a", 1, Swift); got != 1 {
		t.Errorf("moves: %v", got)
	}
	if got := Grow(w, "chart", 5); got != 1 {
		t.Errorf("grows: %v", got)
	}
	var r Rounds
	r.Start(w, "round", time.Second, 3, 0, func(*gg.Window) bool { return true })
	if _, on := r.Pass(0); on {
		t.Error("a picture runs")
	}
}

// Every mark has to arrive, also the last one, which started late.
func TestRoundsEndWhole(t *testing.T) {
	const late = .66
	for _, step := range []time.Duration{7 * time.Millisecond, 16 * time.Millisecond, 41 * time.Millisecond, 90 * time.Millisecond} {
		w := moving(t)
		var r Rounds
		r.Start(w, "round", time.Second, 3, late, func(*gg.Window) bool { return true })
		done, before := 0, float32(0)
		for range int(6 * time.Second / step) {
			w.TestStep(step)
			x, on := r.Pass(late)
			if on && x < before {
				done++
			}
			if !on && before > 0 {
				if before < .8 {
					t.Fatalf("step %v: stops at %.2f of a round", step, before)
				}
				done++
			}
			before = x
		}
		if done != 3 {
			t.Errorf("step %v: %d rounds arrived, want 3", step, done)
		}
	}
}

// A chart waits below the window's edge and grows when it is scrolled to.
func TestAChartGrowsWhenItIsSeen(t *testing.T) {
	grown, above := float32(0), float32(5000)
	w := moving(t)
	w.SetView(func(w *gg.Window) gg.View {
		grown = Grow(w, "chart", 0)
		c := Bare(gg.ContainerCfg{Width: 10, Height: 10, Sizing: gg.FixedFixed})
		Seen(&c, "chart")
		return gg.Column(Bare(gg.ContainerCfg{Content: []gg.View{
			gg.Row(Bare(gg.ContainerCfg{Width: 10, Height: above, Sizing: gg.FixedFixed})), gg.Row(c)}}))
	})
	wait := func() {
		for range 60 {
			w.TestStep(20 * time.Millisecond)
			w.TestRender(nil)
		}
	}
	if wait(); grown != 0 {
		t.Fatalf("grown to %v out of sight", grown)
	}
	above = 10
	w.TestRender(nil)
	w.TestStep(100 * time.Millisecond)
	w.TestRender(nil)
	if grown <= 0 || grown >= 1 {
		t.Fatalf("grown to %v when it comes in sight", grown)
	}
	if wait(); grown != 1 {
		t.Fatalf("grown to %v in the end", grown)
	}
}
