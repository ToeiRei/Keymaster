// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that focus is marked for keyboard use only and that details
// show at once.

package stage_test

import (
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func TestFocusIsMarkedForTheKeyboardOnly(t *testing.T) {
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		return stage.New(w).Button(stage.Button{ID: "go", Label: "Go", Do: func(*gg.Window) {}})
	})
	w.TestRender(nil)
	marked := func() bool { return stage.Focused(w, kittest.ID(t, w, "go")) }
	kittest.Click(t, w, "go")
	if marked() {
		t.Fatal("marked after a click")
	}
	w.EventFn(&gg.Event{Type: gg.EventKeyDown, KeyCode: gg.KeyTab})
	w.TestRender(nil)
	w.TestRender(nil)
	if !marked() {
		t.Fatalf("no mark after Tab, the focus is on %q", w.FocusID())
	}
	w.EventFn(&gg.Event{Type: gg.EventMouseMove, MouseX: 500, MouseY: 500})
	w.TestRender(nil)
	if marked() {
		t.Fatal("still marked when the pointer moves")
	}
}

func TestDetailsShowAtOnce(t *testing.T) {
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		mark := gg.Row(stage.Bare(gg.ContainerCfg{ID: "mark", Width: 40, Height: 40, Sizing: gg.FixedFixed}))
		return stage.New(w).Details("mark", "Monday", []stage.Detail{{Label: "deployed", Value: "3"}}, mark)
	})
	if strings.Contains(kittest.Texts(w), "Monday") {
		t.Fatal("shown without the pointer")
	}
	w.EventFn(&gg.Event{Type: gg.EventMouseMove, MouseX: 20, MouseY: 20})
	w.FrameFn()
	if s := kittest.Texts(w); !strings.Contains(s, "Monday\ndeployed\n3") {
		t.Fatalf("details:\n%s", s)
	}
	w.EventFn(&gg.Event{Type: gg.EventMouseMove, MouseX: 500, MouseY: 500})
	w.FrameFn()
	if strings.Contains(kittest.Texts(w), "Monday") {
		t.Fatal("stays after the pointer left")
	}
}
