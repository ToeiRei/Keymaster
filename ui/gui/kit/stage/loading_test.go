// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage

import (
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

func TestLoadingWaitsAndEnds(t *testing.T) {
	here := true
	w := gg.NewTestWindow(t, gg.WindowCfg{Width: 400, Height: 300, OnInit: func(w *gg.Window) {
		w.SetView(func(w *gg.Window) gg.View {
			if !here {
				return gg.Column(gg.ContainerCfg{})
			}
			return New(w).Loading("load", "Loading", 200)
		})
	}})
	w.TestRender(nil)
	l, _ := gg.StateMap[string, *loadingLogo](w, loadings, 0).Get("load")
	if l == nil {
		t.Fatal("nothing waits")
	}
	if _, seen := l.pose(); seen {
		t.Fatal("it flashes")
	}
	for range 40 {
		w.TestStep(logoTick)
	}
	if _, seen := l.pose(); !seen {
		t.Fatal("nothing moves")
	}
	here = false
	w.InvalidateLayout()
	for range 30 {
		w.TestStep(100 * time.Millisecond)
	}
	if w.HasAnimation(loadings + ":load") {
		t.Fatal("it goes on out of sight")
	}
}

// Every picture of the display has to move the logo, however fast it is.
func TestLoadingMovesWithEveryFrame(t *testing.T) {
	w := gg.NewTestWindow(t, gg.WindowCfg{Width: 400, Height: 300, OnInit: func(w *gg.Window) {
		w.SetView(func(w *gg.Window) gg.View { return New(w).Loading("load", "Loading", 200) })
	}})
	w.TestRender(nil)
	l, _ := gg.StateMap[string, *loadingLogo](w, loadings, 0).Get("load")
	w.TestStep(time.Millisecond)
	for i := range 200 {
		before := l.at
		w.TestStep(time.Second / 120)
		if l.at == before {
			t.Fatalf("frame %d stands still", i)
		}
	}
}

// Nothing in a round jumps or halts: from one picture to the next no part of the
// logo goes far, and the ring runs on as long as it is open.
func TestLoadingRoundIsSmooth(t *testing.T) {
	const frames = 576
	at := func(i int) logoPose { return logoLoading(float32(i%frames) / frames) }
	for i := range frames {
		a, b := at(i), at(i+1)
		run := b.from - a.from
		if i == frames-1 {
			run += 1440
		}
		if run <= 0 || run > 12 {
			t.Errorf("frame %d: the ring runs %.1f degrees", i, run)
		}
		if head := run + b.sweep - a.sweep; head < 0 {
			t.Errorf("frame %d: the head of the ring runs back %.1f degrees", i, head)
		}
		moves := []float32{b.x - a.x, b.y - a.y, b.r - a.r, b.foot - a.foot}
		for n := range a.arms {
			p, q := a.arms[n], b.arms[n]
			if p.long > .5 && q.long > .5 {
				moves = append(moves, q.x-p.x, q.y-p.y, q.long-p.long)
			}
		}
		for n, d := range moves {
			if d > 1.6 || d < -1.6 {
				t.Errorf("frame %d: part %d goes %.2f", i, n, d)
			}
		}
	}
}
