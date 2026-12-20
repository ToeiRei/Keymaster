// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

func testWindow(t *testing.T) *gg.Window {
	t.Helper()
	t.Cleanup(kit.Wait)
	w := gg.NewTestWindow(t, gg.WindowCfg{State: newApp(Options{Client: testui.NewClient()}), Width: 1100, Height: 720,
		OnInit: func(w *gg.Window) { w.SetView(mainView) }})
	w.TestRender(mainView)
	return w
}

func TestNavigationSwitchesPages(t *testing.T) {
	w := testWindow(t)
	if got := gg.State[app](w).page; got != "dashboard" {
		t.Fatalf("start page = %q", got)
	}
	ids := w.ResolveID(navID)
	if len(ids) != 1 {
		t.Fatalf("nav IDs: %v", ids)
	}
	// Down moves the cursor, Space picks the entry; not TestKey for Space,
	// focusing again puts the cursor back on the selection
	if err := w.TestKey(ids[0], gg.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	w.EventFn(&gg.Event{Type: gg.EventKeyDown, KeyCode: gg.KeySpace})
	w.TestRender(mainView)
	if got := gg.State[app](w).page; got != "publickeys" {
		t.Fatalf("page after Down, Space = %q", got)
	}
}

func TestMainViewIsClean(t *testing.T) {
	w := testWindow(t)
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
}

func TestWindowTitleNamesTheProfile(t *testing.T) {
	if got := windowTitle(Options{}); got != "Keymaster" {
		t.Errorf("title = %q", got)
	}
	if got := windowTitle(Options{Profile: "prod"}); got != "Keymaster · prod" {
		t.Errorf("title = %q", got)
	}
}
