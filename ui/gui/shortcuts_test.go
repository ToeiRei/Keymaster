// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/publickey"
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
