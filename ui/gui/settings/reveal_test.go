// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests showing a file in the file manager and picking a background
// pattern.

package settings

import (
	"errors"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func TestRevealing(t *testing.T) {
	for goos, want := range map[string][]string{
		"darwin":  {"open", "-R", "/a b/c.yaml"},
		"windows": {"explorer", "/select,", "/a b/c.yaml"},
		"linux":   {"xdg-open", "/a b"},
		"plan9":   nil,
	} {
		if got := revealing(goos, "/a b/c.yaml"); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

func TestAFileIsShownInItsFolder(t *testing.T) {
	oldCan, oldStart := canReveal, startReveal
	t.Cleanup(func() { canReveal, startReveal = oldCan, oldStart })
	shown := make(chan string, 1)
	startReveal = func(path string) error { shown <- path; return errors.New("no such folder") }
	p := New(Prefs{Language: "en", Activity: client.AuditAll}, nil, nil, Env{ConfigFile: "/etc/km.yaml", LogFile: "/var/km.log"})
	w := kittest.Window(t, nil, p.View)

	canReveal = false
	w.TestRender(nil)
	if kittest.Shown(w, LogShowID) {
		t.Error("offers what does not work here")
	}
	canReveal = true
	w.TestRender(nil)
	w.ScrollToView(kittest.ID(t, w, LogShowID))
	w.TestRender(nil)
	kittest.Click(t, w, LogShowID)
	if got := <-shown; got != "/var/km.log" {
		t.Errorf("shows %q", got)
	}
	kittest.Pump(t, w, w.DialogIsVisible)
}

func TestABackdropIsPicked(t *testing.T) {
	p := New(Prefs{Language: "en"}, nil, nil, Env{})
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	id := stage.ChoiceID(BackdropID, "grain")
	w.ScrollToView(kittest.ID(t, w, id))
	w.TestRender(nil)
	kittest.Click(t, w, id)
	if p.Prefs().Background != "grain" {
		t.Errorf("background %q", p.Prefs().Background)
	}
}
