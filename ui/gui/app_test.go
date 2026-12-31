// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"slices"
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
	// Down moves the cursor, Space picks the entry
	if err := w.TestKey(ids[0], gg.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	w.EventFn(&gg.Event{Type: gg.EventKeyDown, KeyCode: gg.KeySpace})
	w.TestRender(mainView)
	if got := gg.State[app](w).page; got != "accounts" {
		t.Fatalf("page after Down, Space = %q", got)
	}
}

func TestGoToShowsAPageAndTellsIt(t *testing.T) {
	w := testWindow(t)
	kit.GoTo(w, kit.Place{Page: "tags"})
	if got := gg.State[app](w).page; got != "tags" {
		t.Fatalf("page %q", got)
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

// refreshes counts the page's refreshes.
type refreshes struct{ n int }

func (r *refreshes) View(*gg.Window) gg.View { return kit.Muted("page") }
func (r *refreshes) Refresh(*gg.Window)      { r.n++ }

func TestShowingAPageAgainRefreshesIt(t *testing.T) {
	w := testWindow(t)
	a := gg.State[app](w)
	r := &refreshes{}
	a.pages["tags"] = r
	a.show(w, "tags")
	w.TestRender(mainView)
	a.show(w, "dashboard")
	a.show(w, "tags")
	if r.n != 1 {
		t.Fatalf("%d refreshes, want 1 (only on return)", r.n)
	}
}

func TestNewLanguageRebuildsPages(t *testing.T) {
	w := testWindow(t)
	a := gg.State[app](w)
	dash, set := a.pages["dashboard"], a.pages["settings"]
	a.applied(w, Prefs{Language: a.opts.Prefs.Language, Theme: "light"})
	if a.pages["dashboard"] != dash {
		t.Fatal("rebuilt without a new language")
	}
	a.applied(w, Prefs{Language: "de"})
	if a.pages["dashboard"] == dash || a.pages["settings"] != set {
		t.Fatal("a new language should rebuild every page but the settings")
	}
	if a.opts.Prefs.Language != "de" {
		t.Fatal("prefs not kept")
	}
}

func TestTestEntryOnlyWithTest(t *testing.T) {
	plain := newApp(Options{Client: testui.NewClient()})
	if slices.Contains(plain.nav(), testPage) || plain.pages["test"] != nil {
		t.Fatal("test entry without --test")
	}
	a := newApp(Options{Client: testui.NewClient(), Test: true})
	if !slices.Contains(a.nav(), testPage) || a.pages["test"] == nil || testPage.name() != "Test" {
		t.Fatal("no test entry with --test")
	}
	for _, p := range pages {
		if _, ok := flows[p.id]; !ok && a.pages[p.id] == nil {
			t.Errorf("no page for %s", p.id)
		}
	}
}

// A page that is shown without a click is drawn at once and not with the next
// move of the pointer.
func TestAPageShownFromAQueueIsDrawn(t *testing.T) {
	w, _ := profileWindow(t)
	for i := 0; i < 50 && w.FrameFn(); i++ {
	}
	w.QueueCommand(func(w *gg.Window) { gg.State[app](w).show(w, "help") })
	if !w.FrameFn() {
		t.Error("the page is not drawn")
	}
}
