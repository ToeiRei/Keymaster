// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that the logo moves on a click and then comes to rest.

package stage

import (
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

func TestLogoMovesOnAClickAndComesToRest(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		w := gg.NewTestWindow(t, gg.WindowCfg{Width: 200, Height: 200, OnInit: func(w *gg.Window) {
			w.SetView(func(w *gg.Window) gg.View { return New(w).LogoHome("home", 24, nil) })
		}})
		Still(w, reduced)
		w.TestRender(nil)
		const moving = "motion:home:click"
		if w.HasAnimation(moving) {
			t.Fatal("it moves before anything happened")
		}
		if err := w.TestClick("home"); err != nil {
			t.Fatal(err)
		}
		w.TestRender(nil)
		if w.HasAnimation(moving) == reduced {
			t.Fatalf("reduced motion %v: moves %v", reduced, !reduced)
		}
		for range 100 {
			w.TestStep(20 * time.Millisecond)
		}
		if w.HasAnimation(moving) {
			t.Fatal("it does not come to rest")
		}
	}
}
