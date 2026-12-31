// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that each rule is on one page and that a selection holds no
// hidden rule.

package tags

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// Every rule is on one page, however many a group has, and a selection never
// holds a rule that is out of sight.
func TestRulesHavePages(t *testing.T) {
	const many = 2*pageRules + 7
	cl := testui.NewClient()
	var last client.RuleId
	for i := range many {
		r, err := cl.CreateRule(context.Background(), client.Rule{PublicKeyTag: "team:one", AccountTag: fmt.Sprintf("a:%02d", i)})
		if err != nil {
			t.Fatal(err)
		}
		last = r.Id
	}
	p := NewRules(cl)
	w := rulePage(t, p)
	seen := map[client.RuleId]bool{}
	for n := range 3 {
		page := p.onPage(p.shown())
		for _, r := range page {
			if seen[r.rule.Id] {
				t.Fatalf("rule %d is on two pages", r.rule.Id)
			}
			seen[r.rule.Id] = true
		}
		if text := fmt.Sprintf("Rules %d to %d of %d", n*pageRules+1, min((n+1)*pageRules, many), many); !strings.Contains(kittest.Texts(w), text) {
			t.Fatalf("page %d does not say %q", n, text)
		}
		kittest.Click(t, w, RulesID+"_all")
		if len(p.selected) != len(page) {
			t.Fatalf("page %d: %d selected of %d", n, len(p.selected), len(page))
		}
		if n < 2 {
			kittest.Click(t, w, NextRulesID)
			w.TestRender(nil)
			if len(p.selected) != 0 {
				t.Fatal("the selection of the other page is still there")
			}
		}
	}
	if len(seen) != many {
		t.Fatalf("%d of %d rules on the pages", len(seen), many)
	}

	// a search starts at the first page, and one page has nothing to turn
	p.search = "a:01"
	w.TestRender(nil)
	w.TestRender(nil)
	if p.page != 0 || kittest.Shown(w, NextRulesID) {
		t.Fatalf("a search shows page %d", p.page)
	}

	// another page asks for a rule on the last one
	p.Place(w, kit.Place{Key: fmt.Sprint(int(last))})
	w.TestRender(nil)
	w.TestRender(nil)
	if p.page != 2 || !p.isOpen(last) {
		t.Fatalf("page %d, open %v", p.page, p.isOpen(last))
	}
}
