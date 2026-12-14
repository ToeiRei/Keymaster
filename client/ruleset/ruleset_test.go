// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ruleset

import (
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

func TestRuleset(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	mine := client.PublicKey{Id: 1, Tags: []string{"mine"}}
	other := client.PublicKey{Id: 2}
	expired := client.PublicKey{Id: 3}
	rules := []client.Rule{
		{Id: 1, PublicKeyTag: "mine"},              // mine to all accounts
		{Id: 2, PublicKeyId: 2, AccountTag: "web"}, // other to a tag only
		{Id: 3, PublicKeyId: 3, ExpiresAt: past},   // expired, all accounts
		{Id: 4, PublicKeyId: 2, AccountId: 5, ExpiresAt: future},
	}
	if !AllAccounts(rules, mine, now) || AllAccounts(rules, other, now) || AllAccounts(rules, expired, now) {
		t.Fatal("AllAccounts: a tag rule counts, an account-tag or expired rule does not")
	}
	active, total := Count(rules, now, func(r client.Rule) bool { return r.MatchesKey(other) || r.MatchesKey(expired) })
	if active != 2 || total != 3 {
		t.Fatalf("Count = %d/%d, want 2/3", active, total)
	}
	if r, ok := Find(rules, client.Rule{PublicKeyId: 2, AccountId: 5}); !ok || r.Id != 4 {
		t.Fatalf("Find = %+v, %v", r, ok)
	}
	if _, ok := Find(rules, client.Rule{PublicKeyId: 2, AccountId: 6}); ok {
		t.Fatal("Find matched another target")
	}
}
