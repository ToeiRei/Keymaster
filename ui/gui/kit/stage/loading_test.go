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
	if len(w.ResolveID("load_logo")) != 0 {
		t.Fatal("it flashes")
	}
	for range 40 {
		w.TestStep(logoTick)
	}
	w.TestRender(nil)
	if len(w.ResolveID("load_logo")) != 1 {
		t.Fatal("nothing moves")
	}
	here = false
	for range 30 {
		w.TestStep(100 * time.Millisecond)
	}
	if w.HasAnimation(loadings + ":load") {
		t.Fatal("it goes on out of sight")
	}
}

func TestLoadingRoundIsWhole(t *testing.T) {
	a, b := logoLoading(0), logoLoading(.99999)
	if d := a.x - b.x + a.r - b.r + a.sweep - b.sweep; d > .1 || d < -.1 {
		t.Errorf("it jumps from %+v to %+v", b, a)
	}
}
