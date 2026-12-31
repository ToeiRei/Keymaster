// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func pickerWindow(t *testing.T) (*gg.Window, *picker) {
	t.Helper()
	p := newPicker([]ProfileChoice{{"main", "", "sqlite"}, {"event", "Summer event", "postgres"}})
	w := kittest.Window(t, p, pickerView)
	quitOnEscape(w)
	w.TestRender(nil)
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	return w, p
}

func TestPickerStartsTheSelectedProfile(t *testing.T) {
	w, p := pickerWindow(t)
	if err := w.TestKey(kittest.ID(t, w, PickListID), gg.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	w.EventFn(&gg.Event{Type: gg.EventKeyDown, KeyCode: gg.KeySpace})
	w.TestRender(nil)
	kittest.Click(t, w, PickStartID)
	if p.chosen != "event" || !w.CloseRequested() {
		t.Fatalf("chosen %q, closing %v", p.chosen, w.CloseRequested())
	}
}

func TestPickerEnterStartsEscapeQuits(t *testing.T) {
	w, p := pickerWindow(t)
	kittest.Key(t, w, PickListID, gg.KeyEnter)
	if p.chosen != "main" {
		t.Fatalf("Enter chose %q", p.chosen)
	}

	w, p = pickerWindow(t)
	w.SetFocus(kittest.ID(t, w, PickListID))
	w.EventFn(&gg.Event{Type: gg.EventKeyDown, KeyCode: gg.KeyEscape})
	if p.chosen != "" || !w.CloseRequested() {
		t.Fatalf("Escape: chosen %q, closing %v", p.chosen, w.CloseRequested())
	}
}

func TestPickerQuitChoosesNothing(t *testing.T) {
	w, p := pickerWindow(t)
	kittest.Click(t, w, PickQuitID)
	if p.chosen != "" || !w.CloseRequested() {
		t.Fatalf("chosen %q, closing %v", p.chosen, w.CloseRequested())
	}
}

func TestPickerClickSelectsAndKeysStayInTheList(t *testing.T) {
	w, p := pickerWindow(t)
	kittest.Click(t, w, PickRowPrefix+"event")
	w.TestRender(nil)
	if p.selected != "event" || p.chosen != "" {
		t.Fatalf("selected %q, chosen %q", p.selected, p.chosen)
	}
	kittest.Key(t, w, PickListID, gg.KeyDown)
	if p.selected != "event" {
		t.Fatalf("moved past the end to %q", p.selected)
	}
	kittest.Key(t, w, PickListID, gg.KeyUp)
	if p.selected != "main" {
		t.Fatalf("Up selected %q", p.selected)
	}
}

func TestPickerWithoutProfilesOnlyQuits(t *testing.T) {
	p := newPicker(nil)
	w := kittest.Window(t, p, pickerView)
	w.TestRender(nil)
	if kittest.Shown(w, PickStartID) || !kittest.Shown(w, "pick_copy") {
		t.Fatalf("showing %v", w.EffectiveIDs())
	}
}
