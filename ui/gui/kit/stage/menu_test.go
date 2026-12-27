// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that an open list keeps the pointer from the page and
// another opener takes over.

package stage_test

import (
	"fmt"
	"slices"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// shapeOf is where the control leaf is.
func shapeOf(t *testing.T, w *gg.Window, leaf string) *gg.Shape {
	t.Helper()
	l, ok := w.TestRender(nil).FindByID(kittest.ID(t, w, leaf))
	if !ok {
		t.Fatalf("no %s", leaf)
	}
	return l.Shape
}

func TestAListKeepsThePointerFromThePage(t *testing.T) {
	var picked []string
	beside := 0
	var options []stage.Option
	for i := range 20 {
		options = append(options, stage.Option{Value: fmt.Sprint(i), Label: string(rune('a'+i)) + "-option"})
	}
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		s := stage.New(w)
		views := []gg.View{s.Picker(stage.Picker{ID: "pick", Label: "Pick", Options: options, Values: picked, Width: 200, Pick: func(_ *gg.Window, vs []string) { picked = vs }}),
			s.Button(stage.Button{ID: "beside", Label: "Beside", Do: func(*gg.Window) { beside++ }})}
		for i := range 60 {
			views = append(views, s.Text(fmt.Sprint(i), s.Colors.Text, 14, false))
		}
		return gg.Column(gg.ContainerCfg{ID: "page", Scrollable: true, Sizing: gg.FillFill, Spacing: gg.SpacingPx(400), Content: views})
	})
	event := func(kind gg.EventType, s *gg.Shape, wheel float32) {
		w.EventFn(&gg.Event{Type: kind, MouseX: s.X + s.Width/2, MouseY: s.Y + s.Height/2, ScrollY: wheel, ScrollPrecise: true})
		w.TestRender(nil)
	}
	w.TestRender(nil)
	kittest.Click(t, w, "pick")
	first := shapeOf(t, w, stage.OptionID(1))
	for range 60 {
		event(gg.EventMouseScroll, first, -10)
	}
	if at := w.ScrollVerticalOffset("page"); at != 0 || !stage.PopupOpen(w) {
		t.Fatalf("the wheel at the end of the list moved the page to %v, open %v", at, stage.PopupOpen(w))
	}

	// a press beside it closes it and does nothing else
	event(gg.EventMouseDown, shapeOf(t, w, "beside"), 0)
	event(gg.EventMouseUp, shapeOf(t, w, "beside"), 0)
	if beside != 0 || stage.PopupOpen(w) {
		t.Fatalf("pressed %d times, open %v", beside, stage.PopupOpen(w))
	}
	kittest.Click(t, w, "beside")
	if beside != 1 {
		t.Fatal("the button does not work after the list")
	}

	// the list starts at its top again; letters and End find an option
	kittest.Click(t, w, "pick")
	w.TestRender(nil)
	kittest.Key(t, w, "pick", gg.KeyC)
	kittest.Key(t, w, "pick", gg.KeyEnter)
	if !slices.Equal(picked, []string{"2"}) {
		t.Fatalf("picked %v", picked)
	}
	w.TestRender(nil)
	kittest.Click(t, w, "pick")
	kittest.Key(t, w, "pick", gg.KeyEnd)
	kittest.Key(t, w, "pick", gg.KeyEnter)
	if !slices.Equal(picked, []string{"19"}) {
		t.Fatalf("picked %v", picked)
	}

	// another size of the window closes it
	kittest.Click(t, w, "pick")
	width, height := w.WindowSize()
	w.EventFn(&gg.Event{Type: gg.EventResized, WindowWidth: width - 50, WindowHeight: height})
	w.TestRender(nil)
	if stage.PopupOpen(w) {
		t.Fatal("open after the window changed")
	}
}

func TestAPressOnAnotherOpenerSwitches(t *testing.T) {
	options := []stage.Option{{Value: "a", Label: "a"}, {Value: "b", Label: "b"}}
	picker := func(id string) stage.Picker {
		return stage.Picker{ID: id, Label: id, Options: options, Width: 200, Pick: func(*gg.Window, []string) {}}
	}
	items := []stage.Item{{ID: "item", Label: "Item", Do: func(*gg.Window) {}}}
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		s := stage.New(w)
		return stage.WithMenu(w, stage.Row(0, 60,
			s.Picker(picker("pick")),
			s.FilterButton("filters", "Filters", func() []stage.Picker { return []stage.Picker{picker("one"), picker("two")} }),
			s.DisplayButton("display", "Display", "", func() stage.Display { return stage.Display{Sections: []stage.Picker{picker("group")}} }),
			s.MoreButton("more", "More", items, nil)))
	})
	press := func(id string) {
		at := shapeOf(t, w, id)
		for _, kind := range []gg.EventType{gg.EventMouseDown, gg.EventMouseUp} {
			w.EventFn(&gg.Event{Type: kind, MouseX: at.X + at.Width/2, MouseY: at.Y + at.Height/2})
		}
		w.TestRender(nil)
	}
	w.TestRender(nil)
	for _, id := range []string{"pick", "filters", "display", "more", "pick", "display", "filters", "more", "display"} {
		press(id)
		if !stage.MenuOpen(w, kittest.ID(t, w, id)) {
			t.Fatalf("one press on %s does not open it", id)
		}
	}
	for _, id := range []string{"display", "pick"} {
		if !stage.MenuOpen(w, kittest.ID(t, w, id)) {
			press(id)
		}
		if press(id); stage.PopupOpen(w) {
			t.Fatalf("a second press on %s does not close it", id)
		}
	}
}
