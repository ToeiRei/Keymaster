// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stage_test

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// What lies under an open list, menu or panel does not light up, neither
// under its surface nor beside it.
func TestNothingUnderAPopupIsHovered(t *testing.T) {
	lit, plain := gg.RGB(1, 2, 3), gg.RGB(4, 5, 6)
	options := []stage.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}
	none := func(*gg.Window, []string) {}
	for _, id := range []string{"pick", "menu_button", "display"} {
		t.Run(id, func(t *testing.T) {
			w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
				s := stage.New(w)
				control := s.Picker(stage.Picker{ID: "pick", Label: "Pick", Options: options, Width: 200, Pick: none})
				switch id {
				case "menu_button":
					control = s.MenuButton(stage.Button{ID: id, Label: "Menu"}, []stage.Item{{ID: "off", Label: "Off"}, {ID: "on", Label: "On", Do: func(*gg.Window) {}}})
				case "display":
					control = s.DisplayButton(id, "Display", "", func() stage.Display {
						return stage.Display{Sections: []stage.Picker{{ID: "sort", Label: "Sort", Options: options, Pick: none}}}
					})
				}
				return stage.WithMenu(w, gg.Column(stage.Bare(gg.ContainerCfg{ID: "under", Sizing: gg.FillFill, Color: plain, Hover: gg.HoverStyle{Color: lit}, Content: []gg.View{control}})))
			})
			color := func(x, y float32) gg.Color {
				w.EventFn(&gg.Event{Type: gg.EventMouseMove, MouseX: x, MouseY: y})
				w.TestRender(nil)
				return shapeOf(t, w, "under").Color
			}
			at := shapeOf(t, w, id)
			x, y := at.X, at.Y+at.Height
			if color(x+20, y+20) != lit {
				t.Fatal("not hovered without a popup, the test shows nothing")
			}
			kittest.Click(t, w, id)
			w.TestRender(nil)
			if !stage.PopupOpen(w) {
				t.Fatal("not open")
			}
			for d := float32(0); d < 60; d += 3 {
				if color(x+20, y+d) != plain {
					t.Fatalf("hovered through the popup, %v under its control", d)
				}
			}
			if color(700, 500) != plain {
				t.Fatal("hovered beside the popup")
			}
			stage.ClosePopups(w)
			if color(x+20, y+20) != lit {
				t.Fatal("not hovered again once it is closed")
			}
		})
	}
}
