// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that the loading logo appears after a wait and moves
// smoothly.

package stage

import (
	"math"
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

// Nothing in a round jumps: from one picture to the next no part of the logo
// goes far, also where it comes apart and where the round begins again.
func TestLoadingRoundIsSmooth(t *testing.T) {
	const frames = 840
	at := func(i int) logoPose { return logoLoading(float32(i%frames) * loadingLong / frames) }
	for i := range frames {
		a, b := ends(at(i)), ends(at(i+1))
		for n := range min(len(a), len(b)) {
			if d := math.Hypot(float64(b[n][0]-a[n][0]), float64(b[n][1]-a[n][1])); d > 3.5 {
				t.Errorf("frame %d: end %d goes %.2f", i, n, d)
			}
		}
	}
}

// ends are those of the key and of its arms, whether they are loose or not.
func ends(p logoPose) [][2]float32 {
	if p.loose != nil {
		arm, key := p.loose[0].points, p.loose[2].points
		return [][2]float32{{key[len(key)-2], key[len(key)-1]}, {arm[0], arm[1]}}
	}
	if p.sweep < 360 {
		// a ring that runs: it ends where the key does and begins where the arms do
		on := func(d float32) [2]float32 {
			sin, cos := math.Sincos(float64(d) * math.Pi / 180)
			return [2]float32{p.x + p.r*float32(cos), p.y + p.r*float32(sin)}
		}
		return [][2]float32{on(p.from), on(p.from + p.sweep)}
	}
	if p.arms[0].long < 27 {
		return nil
	}
	return [][2]float32{{p.x, p.foot}, {p.arms[0].x, p.arms[0].y}}
}
