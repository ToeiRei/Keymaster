// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the keyboard shortcuts of the rules.

package tags

import (
	"fmt"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

func TestTheKeysMoveOverTheRules(t *testing.T) {
	cl := testui.NewClient()
	for i := range 14 {
		if _, err := cl.CreateRule(t.Context(), client.Rule{PublicKeyTag: "team:one", AccountTag: fmt.Sprintf("a:%02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	p := NewRules(cl)
	w := rulePage(t, p)
	rules := p.onPage(p.shown())
	for _, step := range []struct {
		c    kit.Command
		want int
	}{
		{kit.First, 0}, {kit.Down, 1}, {kit.Up, 0}, {kit.Up, 0},
		{kit.HalfDown, 5}, {kit.PageDown, 13}, {kit.Down, 13}, {kit.HalfUp, 8}, {kit.PageUp, 0}, {kit.Last, 13},
	} {
		if !p.Command(w, step.c) {
			t.Fatalf("%v does nothing", step.c)
		}
		w.TestRender(nil)
		if p.active != rules[step.want].rule.Id {
			t.Fatalf("%v leads to rule %d, want %d", step.c, p.active, rules[step.want].rule.Id)
		}
	}
	if !p.Command(w, kit.SelectAll) || len(p.selected) != len(rules) {
		t.Fatalf("%d of %d selected", len(p.selected), len(rules))
	}
	if p.Command(w, kit.Edit) {
		t.Error("edits several rules at once")
	}
	if !p.Command(w, kit.Delete) || !w.DialogIsVisible() {
		t.Error("deletes without a question")
	}
}

func TestTheKeysOpenWhatARuleHas(t *testing.T) {
	cl := testui.NewClient()
	testui.AccessFixture(t, cl)
	p := NewRules(cl)
	w := rulePage(t, p)
	p.Command(w, kit.First)
	w.TestRender(nil)
	if !p.Command(w, kit.Menu) || !stage.PopupOpen(w) {
		t.Fatal("no menu")
	}
	stage.ClosePopups(w)
	if !p.Command(w, kit.Search) || !stage.Typing(w) && w.FocusID() != stage.PathOf(w, crud.SearchID(RulesID)) {
		t.Errorf("focus on %q", w.FocusID())
	}
	if !p.Command(w, kit.Edit) {
		t.Fatal("no editor")
	}
	kittest.Pump(t, w, w.DialogIsVisible)
	w.DialogDismiss()
	if !p.Command(w, kit.New) || kit.Covered(w) == nil {
		t.Error("no new rule")
	}
}

// The key goes through the orders and ends where it began.
func TestTheKeyToSortGoesThroughTheOrders(t *testing.T) {
	p := NewRules(testui.NewClient())
	w := rulePage(t, p)
	press := func(c kit.Command, order string, desc bool) {
		t.Helper()
		if !p.Command(w, c) || p.sortBy != order || p.desc != desc {
			t.Fatalf("sorted by %q, down %v; want %q, %v", p.sortBy, p.desc, order, desc)
		}
	}
	p.sortBy, p.desc = "", false
	for _, order := range ruleOrders {
		press(kit.SortNext, order, false)
		press(kit.SortNextDown, order, true)
		press(kit.SortNext, order, false)
	}
	press(kit.SortNext, "", false)
	if kittest.Shown(w, ruleList) && p.Command(w, kit.Down) {
		t.Error("moves in an empty list")
	}
}
