// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that a stack of banners shows the most important one until
// it is opened.

package stage_test

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func TestStackShowsTheMostImportantNoteUntilItIsOpened(t *testing.T) {
	open, did := false, ""
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		s := stage.New(w)
		note := func(tone stage.Tone, id string) stage.Note {
			return stage.Note{Tone: tone, Icon: stage.IconInfo, Title: id, Said: stage.Said{Text: "text"},
				Buttons: []gg.View{s.Button(stage.Button{ID: id, Label: id, Do: func(*gg.Window) { did = id }})}}
		}
		return s.Stack("notes", 800, open, func(*gg.Window) { open = !open }, note(stage.ToneMuted, "muted"), note(stage.ToneWarn, "warn"), note(stage.ToneBad, "bad"))
	})
	place := func(id string) *gg.Shape {
		t.Helper()
		l, ok := w.TestRender(nil).FindByID(kittest.ID(t, w, id))
		if !ok {
			t.Fatalf("%s is not there", id)
		}
		return l.Shape
	}
	height := place("notes").Height
	if height > 120 {
		t.Errorf("a stack is %v high", height)
	}
	// a button on the stack does what it says and does not open it
	kittest.Click(t, w, "bad")
	if did != "bad" || open {
		t.Fatalf("did %q, open %v", did, open)
	}
	kittest.Click(t, w, stage.StackOpenID("notes"))
	if !open {
		t.Fatal("it does not open")
	}
	if a, b, c := place("bad").Y, place("warn").Y, place("muted").Y; a >= b || b >= c {
		t.Errorf("the notes are at %v, %v, %v", a, b, c)
	}
	kittest.Click(t, w, "muted")
	kittest.Click(t, w, stage.StackCloseID("notes"))
	if did != "muted" || open || place("notes").Height != height {
		t.Errorf("did %q, open %v, %v high", did, open, place("notes").Height)
	}
	// the cards behind it end where they are told to: their edge is not cut off
	var ends func(l *gg.Layout, clip float32)
	seen := 0
	ends = func(l *gg.Layout, clip float32) {
		if l.Shape != nil {
			end := l.Shape.Y + l.Shape.Height
			if l.Shape.SizeBorder > 0 && l.Shape.Width > 700 && l.Shape.Width < 800 {
				if seen++; end > clip-4 {
					t.Errorf("a card ends at %v, cut off at %v", end, clip)
				}
			}
			if l.Shape.Clip {
				clip = end
			}
		}
		for i := range l.Children {
			ends(&l.Children[i], clip)
		}
	}
	if ends(w.TestRender(nil), 1e6); seen != 2 {
		t.Errorf("%d cards show behind the first", seen)
	}
	// anywhere else a click on the stack opens it as well
	at := *place("notes")
	for _, kind := range []gg.EventType{gg.EventMouseDown, gg.EventMouseUp} {
		w.EventFn(&gg.Event{Type: kind, MouseX: at.X + 120, MouseY: at.Y + 20})
	}
	if !open {
		t.Error("a click beside the buttons does not open it")
	}
}
