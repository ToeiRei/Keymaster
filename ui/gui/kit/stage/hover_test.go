// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests hover under open popups, busy buttons and the keeping of
// line breaks.

package stage_test

import (
	"strings"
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

// A primary button keeps its white text while it is busy: gray would not be
// seen on its color.
func TestABusyPrimaryButtonCanBeRead(t *testing.T) {
	for _, busy := range []bool{false, true} {
		w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
			return stage.New(w).Button(stage.Button{ID: "go", Label: "Again", Kind: stage.Primary, Busy: busy, Do: func(*gg.Window) {}})
		})
		root := w.TestRender(nil)
		var text func(l *gg.Layout) *gg.Shape
		text = func(l *gg.Layout) *gg.Shape {
			if l.Shape.TC != nil && l.Shape.TC.Text == "Again" {
				return l.Shape
			}
			for i := range l.Children {
				if s := text(&l.Children[i]); s != nil {
					return s
				}
			}
			return nil
		}
		found := text(root)
		if found == nil {
			t.Fatal("no label")
		}
		if c := found.TC.TextStyle.Color; c.R != 255 || c.G != 255 || c.B != 255 {
			t.Errorf("busy %v: the label is %v", busy, c)
		}
	}
}

func TestLinesKeepsTheLinesOfAText(t *testing.T) {
	w := kittest.Window(t, nil, func(*gg.Window) gg.View { return gg.Row(gg.ContainerCfg{}) })
	s := stage.New(w)
	text := "first\n\n" + strings.Repeat("long ", 40) + "\nlast"
	lines := s.Lines(text, stage.SizeText, false, 200)
	if len(lines) < 6 || lines[0] != "first" || lines[1] != "" || lines[len(lines)-1] != "last" {
		t.Fatalf("lines = %q", lines)
	}
	for _, l := range lines {
		if strings.Contains(l, "\n") || s.TextWidth(l, stage.SizeText, false) > 200 {
			t.Errorf("%q does not fit", l)
		}
	}
}
