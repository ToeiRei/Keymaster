// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that a deleted row leaves a table with a smooth motion.

package table

import (
	"fmt"
	"slices"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func many(n int) []host {
	hs := make([]host, n)
	for i := range hs {
		hs[i] = host{fmt.Sprintf("host-%03d", i), 22}
	}
	return hs
}

// lies is where the text is drawn, -1 if it is not.
func lies(l *gg.Layout, text string) float32 {
	if l.Shape != nil && l.Shape.TC != nil && l.Shape.TC.Text == text {
		return l.Shape.Y
	}
	for i := range l.Children {
		if y := lies(&l.Children[i], text); y >= 0 {
			return y
		}
	}
	return -1
}

// The rows around a deleted one close the gap in small steps, wherever the
// table is scrolled to.
func TestADeletedRowLeavesSoftly(t *testing.T) {
	for _, scroll := range []float32{0, -61, -300, -100000} {
		// above what is in sight, cut off at its edge, and in the middle
		for _, row := range []int{-3, -1, 0, 2} {
			tb := hosts()
			all := many(40)
			tb.SetItems(all)
			w := kittest.Window(t, nil, tb.View)
			w.TestRender(nil)
			list := kittest.ID(t, w, rowsID)
			w.ScrollVerticalTo(list, scroll)
			stage.Still(w, false)
			w.TestStep(0)
			w.TestStep(0)
			first := int(-w.ScrollVerticalOffset(list) / rowHeight)
			gone := first + row
			if gone < 0 {
				continue
			}
			watched := all[first+5].name
			tb.Leave()
			tb.SetItems(slices.Delete(slices.Clone(all), gone, gone+1))
			before := lies(w.TestRender(nil), watched)
			if before < 0 {
				t.Fatalf("%s is not in sight", watched)
			}
			for i := range 30 {
				w.TestStep(16 * time.Millisecond)
				y := lies(w.TestRender(nil), watched)
				if d := before - y; d < -rowHeight/3 || d > rowHeight/3 {
					t.Errorf("scrolled to %v, row %d: jumps by %v in frame %d", scroll, row, d, i)
				}
				before = y
			}
		}
	}
}
