// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the keyboard shortcuts in a full app window.

package gui

import (
	"runtime"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/account"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/publickey"
	"github.com/toeirei/keymaster/v2/ui/gui/settings"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// onPage is a window like the app's that shows page once shown is there.
func onPage(t *testing.T, page, shown string) *gg.Window {
	t.Helper()
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	w := kittest.Window(t, newApp(Options{Client: cl}), mainView)
	w.OnEvent = shortcuts
	gg.State[app](w).show(w, page)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, shown) })
	return w
}

// types sends the character r, whatever has the focus.
func types(w *gg.Window, r rune) {
	w.EventFn(&gg.Event{Type: gg.EventChar, CharCode: uint32(r), IMEText: string(r)})
	w.TestRender(nil)
}

func presses(w *gg.Window, k gg.KeyCode, mods gg.Modifier) {
	w.EventFn(&gg.Event{Type: gg.EventKeyDown, KeyCode: k, Modifiers: mods})
	w.TestRender(nil)
}

const keysTable = publickey.ID + "_table"

func TestSlashSearchesAndIsNotTyped(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	types(w, '/')
	search := kittest.ID(t, w, crud.SearchID(publickey.ID))
	if !w.IsFocus(search) {
		t.Fatalf("focus on %q", w.FocusID())
	}
	// what is typed there is no shortcut, nor is a key the field leaves alone
	for _, r := range "aedr?/q" {
		types(w, r)
	}
	presses(w, gg.KeyDelete, 0)
	presses(w, gg.KeyU, gg.ModCtrl)
	if w.DialogIsVisible() || !w.IsFocus(search) || gg.State[app](w).page != "publickeys" {
		t.Fatalf("typing ran a shortcut; focus on %q", w.FocusID())
	}
}

func TestShortcutsOfAList(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	types(w, 'j')
	if !w.IsFocus(kittest.ID(t, w, keysTable)) {
		t.Fatalf("j left the focus on %q", w.FocusID())
	}
	types(w, 'm')
	if !stage.PopupOpen(w) {
		t.Fatal("m opened no menu")
	}
	// the menu is in front
	types(w, 'e')
	if w.DialogIsVisible() {
		t.Fatal("a shortcut ran behind the menu")
	}
	stage.ClosePopups(w)
	types(w, 'o')
	if !stage.PopupOpen(w) {
		t.Fatal("o opened no view options")
	}
	stage.ClosePopups(w)
	presses(w, gg.KeyDelete, 0)
	if !kittest.Shown(w, kit.YesID) {
		t.Fatal("Delete did not ask")
	}
	w.DialogDismiss()
	w.TestRender(nil)
	types(w, 'e')
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, crud.SaveID) })
	// neither of these runs behind the dialog
	w.SetFocus(kittest.ID(t, w, crud.CancelID))
	types(w, '?')
	if gg.State[app](w).page != "publickeys" {
		t.Fatal("? ran behind the dialog")
	}
}

func TestSavePressesTheButtonInFront(t *testing.T) {
	w := onPage(t, "tags", "tags_table")
	if stage.PressSave(w) {
		t.Fatal("there is nothing to save on the list")
	}
	types(w, 'j')
	types(w, 'e')
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, crud.SaveID) })
	// the field gets the focus once it is there
	w.TestRender(nil)
	if !stage.Typing(w) {
		t.Fatalf("focus on %q", w.FocusID())
	}
	for _, r := range "fresh" {
		types(w, r)
	}
	presses(w, gg.KeyS, gg.ModSuper)
	kittest.Pump(t, w, func() bool { return !w.DialogIsVisible() })

	// a question in front of a page with a button to save hides it
	gg.State[app](w).show(w, "rules")
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, tags.RulesID+"_create") })
	types(w, 'a')
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, crud.SaveID) })
	kit.Confirm(w, "Sure?", "Really", func(*gg.Window) {})
	w.TestRender(nil)
	w.TestRender(nil)
	if stage.PressSave(w) {
		t.Fatal("saved behind the question")
	}
}

func TestQuitOnlyInTheMenu(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	a := gg.State[app](w)
	if a.command(w, kit.Quit) {
		t.Fatal("q quits from a list")
	}
	w.SetFocus(kittest.ID(t, w, navID))
	if !a.command(w, kit.Quit) {
		t.Fatal("q does not quit from the menu")
	}
}

func TestQuestionMarkShowsTheHelp(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	types(w, '?')
	if got := gg.State[app](w).page; got != "help" {
		t.Fatalf("page %q", got)
	}
}

func TestTheSecretKeysUnlockAPattern(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	stage.WatchKeys(w)
	a := gg.State[app](w)
	arrows := func(keys ...gg.KeyCode) {
		for _, k := range keys {
			presses(w, k, 0)
		}
	}
	rest := []gg.KeyCode{gg.KeyDown, gg.KeyDown, gg.KeyLeft, gg.KeyRight, gg.KeyLeft, gg.KeyRight}
	// not all of them
	arrows(gg.KeyUp, gg.KeyUp)
	arrows(rest[:5]...)
	types(w, 'b')
	if a.opts.Prefs.Unlocked != "" {
		t.Fatal("unlocked too early")
	}
	// one too many at the start does not matter
	arrows(gg.KeyUp, gg.KeyUp, gg.KeyUp)
	arrows(rest...)
	types(w, 'b')
	types(w, 'a')
	if p := a.opts.Prefs; p.Background != stage.Glyphs || p.Unlocked != stage.Glyphs {
		t.Fatalf("background %q, unlocked %q", p.Background, p.Unlocked)
	}
	if w.DialogIsVisible() {
		t.Fatal("the last key ran a shortcut")
	}
	// it is offered from now on, also after another one was picked
	a.show(w, "settings")
	w.TestRender(nil)
	if err := a.settings().Change(w, func(p *Prefs) { p.Background = "" }); err != nil {
		t.Fatal(err)
	}
	w.TestRender(nil)
	id := stage.ChoiceID(settings.BackdropID, stage.Glyphs)
	w.ScrollToView(kittest.ID(t, w, id))
	w.TestRender(nil)
	kittest.Click(t, w, id)
	if a.opts.Prefs.Background != stage.Glyphs {
		t.Errorf("background %q", a.opts.Prefs.Background)
	}
}

func TestRestartClosesTheWindow(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	a := gg.State[app](w)
	var with []string
	a.opts.Profile, a.opts.Restart = "prod", func(profile string) { with = append(with, profile) }
	types(w, 'r')
	if with != nil {
		t.Fatal("reloading the list started the program again")
	}
	// what a dialog holds is not thrown away
	types(w, 'a')
	kittest.Pump(t, w, w.DialogIsVisible)
	presses(w, gg.KeyR, gg.ModCtrl)
	if with != nil || w.CloseRequested() {
		t.Fatal("it started again behind the dialog")
	}
	w.DialogDismiss()
	w.TestRender(nil)
	// it runs while one types a search
	types(w, '/')
	presses(w, gg.KeyR, gg.ModCtrl)
	presses(w, gg.KeyR, gg.ModCtrl)
	if len(with) != 1 || with[0] != "prod" || !w.CloseRequested() {
		t.Fatalf("restarted with %q", with)
	}
}

func TestRestartAsksOnAPageThatCoversTheWindow(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	a := gg.State[app](w)
	restarted := false
	a.opts.Restart = func(string) { restarted = true }
	kit.Cover(w, a.pages["publickeys"])
	w.TestRender(nil)
	presses(w, gg.KeyR, gg.ModSuper)
	if restarted || !kittest.Shown(w, kit.YesID) {
		t.Fatal("it did not ask")
	}
	if err := w.TestClick(kittest.ID(t, w, kit.YesID)); err != nil {
		t.Fatal(err)
	}
	if !restarted || !w.CloseRequested() {
		t.Fatal("Yes did not start it again")
	}
}

func TestTenClicksOnTheLogoTurnTheSoundOnAndOff(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	a, played := gg.State[app](w), 0
	a.sounds = func([]byte) func() (time.Duration, bool) { played++; return nil }
	click := func(times int) {
		for range times {
			if err := w.TestClick(kittest.ID(t, w, navLogoID)); err != nil {
				t.Fatal(err)
			}
		}
	}
	click(loudClicks - 1)
	if a.opts.Prefs.Sound || played != 0 {
		t.Fatal("on too early")
	}
	click(1)
	// the sound starts with the first picture, or in place of all of them
	stage.Opening(w, mainView(w))
	if !a.settings().Prefs().Sound || played != 1 {
		t.Fatalf("not on, played %d", played)
	}
	stage.SkipOpening(w)
	w.TestRender(nil)
	click(loudClicks)
	if a.settings().Prefs().Sound || played != 2 {
		t.Fatalf("not off, played %d", played)
	}
}

func TestBackAndForwardGoWhereOneWas(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	a := gg.State[app](w)
	way := gg.ModAlt
	if runtime.GOOS == "darwin" {
		way = gg.ModSuper
	}
	for _, page := range []string{"tags", "rules"} {
		a.show(w, page)
		w.TestRender(nil)
	}
	for i, step := range []struct {
		key  gg.KeyCode
		page string
	}{{gg.KeyLeft, "tags"}, {gg.KeyLeft, "publickeys"}, {gg.KeyRight, "tags"}, {gg.KeyRight, "rules"}, {gg.KeyRight, "rules"}} {
		presses(w, step.key, way)
		w.TestRender(nil)
		if a.page != step.page {
			t.Fatalf("step %d: on %s, not %s", i, a.page, step.page)
		}
	}
	presses(w, gg.KeyLeft, way)
	w.TestRender(nil)
	a.show(w, "accounts")
	w.TestRender(nil)
	if len(a.history.ahead) != 0 {
		t.Error("there is a way forward from a new page")
	}
}

func TestTheNavigationLeadsBackToTheList(t *testing.T) {
	w := onPage(t, "accounts", account.ID+"_table")
	a := gg.State[app](w)
	page := a.pages["accounts"].(*account.Page)
	for _, from := range []string{"accounts", "tags"} {
		page.Retrace(w, "1")
		w.TestRender(nil)
		if page.Trace() == "" {
			t.Fatal("no details to come back from")
		}
		a.show(w, from)
		w.TestRender(nil)
		kittest.Click(t, w, navItemID("accounts"))
		w.TestRender(nil)
		if a.page != "accounts" || page.Trace() != "" {
			t.Fatalf("from %s to %s with the details of %q", from, a.page, page.Trace())
		}
	}
	// and the way back leads to the details again
	if a.back(w); a.page != "tags" {
		t.Fatalf("back to %s", a.page)
	}
}

func TestTheNavigationOpensAndCloses(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	a := gg.State[app](w)
	open := a.navOpen(w)
	presses(w, gg.KeyB, gg.ModCtrl)
	if a.navOpen(w) == open {
		t.Fatal("the shortcut does nothing")
	}
	presses(w, gg.KeyB, gg.ModCtrl)
	if a.navOpen(w) != open {
		t.Fatal("it does not go back")
	}
}

func TestASmallWindowRemembersItsNavigation(t *testing.T) {
	w := onPage(t, "publickeys", keysTable)
	a := gg.State[app](w)
	w.EventFn(&gg.Event{Type: gg.EventResized, WindowWidth: 800, WindowHeight: 700})
	w.TestRender(nil)
	if ww, _ := w.WindowSize(); ww != 800 || a.navOpen(w) {
		t.Fatalf("%d wide, open %v", ww, a.navOpen(w))
	}
	presses(w, gg.KeyB, gg.ModCtrl)
	if !a.navOpen(w) || !a.settings().Prefs().OpenNav || a.settings().Prefs().NarrowNav {
		t.Fatalf("kept as %+v", a.settings().Prefs())
	}
}
