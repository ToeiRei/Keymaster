// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that an outset view reaches past both edges of its width.

package stage

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
)

func TestOutsetReachesPastBothEdges(t *testing.T) {
	w := gg.NewWindow(gg.WindowCfg{State: &struct{}{}, Width: 400, Height: 200})
	defer w.WindowCleanup()
	l := w.TestRender(func(*gg.Window) gg.View {
		return gg.Column(Bare(gg.ContainerCfg{Width: 300, Sizing: gg.FixedFit, Padding: gg.PadAll(20), Spacing: gg.NoSpacing, Content: []gg.View{
			Outset(260, 8, gg.Row(Bare(gg.ContainerCfg{ID: "row", Width: 276, Height: 30, Sizing: gg.FixedFixed}))),
			gg.Row(Bare(gg.ContainerCfg{ID: "below", Width: 260, Height: 30, Sizing: gg.FixedFixed})),
		}}))
	})
	row, _ := l.FindByID("row")
	below, _ := l.FindByID("below")
	if row.Shape.X != below.Shape.X-8 || row.Shape.Width != 276 || below.Shape.Y != row.Shape.Y+30 {
		t.Errorf("row at %v,%v width %v, below at %v,%v", row.Shape.X, row.Shape.Y, row.Shape.Width, below.Shape.X, below.Shape.Y)
	}
}
