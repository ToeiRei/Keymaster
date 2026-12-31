// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the dialog that tells why a key may log in to an account.

package tags

import (
	"fmt"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func TestBehindAreTheRulesOfAnAccess(t *testing.T) {
	rules := []client.Rule{{Id: 1}, {Id: 2}, {Id: 3}}
	got := Behind(client.Access{Via: []client.AccessSource{{Rule: 3}, {Rule: 1}, {Rule: 9}}}, rules)
	if len(got) != 2 || got[0].Id != 1 || got[1].Id != 3 {
		t.Errorf("got %+v", got)
	}
	if got := Behind(client.Access{}, rules); len(got) != 0 {
		t.Errorf("nothing lets in, got %+v", got)
	}
}

func TestWhyLeadsToAllItNames(t *testing.T) {
	key := client.PublicKey{Id: 4, Comment: "laptop", Tags: []string{"team:one"}}
	account := client.Account{Id: 7, Username: "root", Host: "web", Port: 22}
	rules := []client.Rule{{Id: 11, PublicKeyId: 4, AccountId: 7}, {Id: 12, PublicKeyTag: "team:one"}}
	var went []kit.Place
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		kit.OnGoTo(w, func(_ *gg.Window, p kit.Place) { went = append(went, p) })
		return gg.Row(gg.ContainerCfg{ID: "page", Sizing: gg.FillFill})
	})
	w.TestRender(nil)
	for leaf, want := range map[string]kit.Place{
		"why_key": {Page: "publickeys", Key: "4"}, "why_account": {Page: "accounts", Key: "7"}, "why_rule_12": {Page: "rules", Key: "12"},
	} {
		Why(w, key, account, rules)
		w.TestRender(nil)
		w.TestRender(nil)
		if s := kittest.Texts(w); !strings.Contains(s, "laptop") || !strings.Contains(s, "root@web") {
			t.Fatalf("does not name both ends:\n%s", s)
		}
		went = nil
		kittest.Click(t, w, leaf)
		w.TestRender(nil)
		if w.DialogIsVisible() || len(went) != 1 || fmt.Sprint(went[0]) != fmt.Sprint(want) {
			t.Errorf("%s leads to %+v, want %+v", leaf, went, want)
		}
	}
}
