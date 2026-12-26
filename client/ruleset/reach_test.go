// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ruleset_test

import (
	"context"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/i18n"
)

// TestReachesMatchClient compares the counts with the client calls they
// replace. testui counts as the real client does (see bunrewrite's
// TestAccessMatchesTestui).
func TestReachesMatchClient(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	accounts, err := cl.ListAccounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := cl.ListPublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	live, err := cl.ListRules(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	every, err := cl.ListRules(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	reaches := ruleset.Reaches(client.AccessData{keys, every}, accounts, time.Now())
	if len(reaches) != len(f.Keys) {
		t.Fatalf("%d reaches, want %d", len(reaches), len(f.Keys))
	}
	for _, k := range keys {
		r := reaches[k.Id]
		match := func(rule client.Rule) bool { return rule.MatchesKey(k) }
		if n, m := countMatching(live, match), countMatching(every, match); r.ActiveRules != n || r.TotalRules != m {
			t.Errorf("%q rules: %d/%d, client %d/%d", k.Comment, r.ActiveRules, r.TotalRules, n, m)
		}
		active, err := cl.ListKeyAccounts(ctx, k.Id, false)
		if err != nil {
			t.Fatal(err)
		}
		all, err := cl.ListKeyAccounts(ctx, k.Id, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.ActiveAccounts != len(active) || r.TotalAccounts != len(all) || len(r.Accounts) != len(all) {
			t.Errorf("%q: %d/%d, client %d/%d", k.Comment, r.ActiveAccounts, r.TotalAccounts, len(active), len(all))
		}
	}
}

// TestCoveragesMatchClient compares the account counts with the client calls
// they replace.
func TestCoveragesMatchClient(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	accounts, err := cl.ListAccounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := cl.ListPublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	live, err := cl.ListRules(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	every, err := cl.ListRules(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	covs := ruleset.Coverages(client.AccessData{keys, every}, accounts, time.Now())
	if len(covs) != len(f.Accounts) {
		t.Fatalf("%d coverages, want %d", len(covs), len(f.Accounts))
	}
	for _, a := range accounts {
		c := covs[a.Id]
		active, err := cl.ListAccountKeys(ctx, a.Id, false)
		if err != nil {
			t.Fatal(err)
		}
		total, err := cl.ListAccountKeys(ctx, a.Id, true)
		if err != nil {
			t.Fatal(err)
		}
		if c.ActiveKeys != len(active) || c.TotalKeys != len(total) {
			t.Errorf("%s keys: %d/%d, client %d/%d", a.Host, c.ActiveKeys, c.TotalKeys, len(active), len(total))
		}
		match := func(rule client.Rule) bool { return rule.MatchesAccount(a.Id, a.Tags) }
		if n, m := countMatching(live, match), countMatching(every, match); c.ActiveRules != n || c.TotalRules != m {
			t.Errorf("%s rules: %d/%d, client %d/%d", a.Host, c.ActiveRules, c.TotalRules, n, m)
		}
	}
}

func countMatching(rules []client.Rule, match func(client.Rule) bool) int {
	n := 0
	for _, r := range rules {
		if match(r) {
			n++
		}
	}
	return n
}

func TestTargetsAreActiveAndReached(t *testing.T) {
	accounts := []client.Account{{Id: 1, IsActive: true}, {Id: 2, IsActive: false}, {Id: 3, IsActive: true}}
	got := ruleset.Targets(accounts, ruleset.Reach{Accounts: []client.AccountId{3, 2}}, ruleset.Reach{Accounts: []client.AccountId{3}})
	if len(got) != 1 || got[0].Id != 3 {
		t.Fatalf("targets %v", got)
	}
}

func TestMatchedAndTexts(t *testing.T) {
	i18n.SetLang("en")
	now := time.Now()
	pks := []client.PublicKey{{Id: 1, Tags: []string{"ops"}}, {Id: 2, Tags: []string{"ops"}, ExpiresAt: now.Add(-time.Hour)}}
	accounts := []client.Account{{Id: 5, IsActive: true, Tags: []string{"web"}}, {Id: 6, Tags: []string{"web"}}}
	r := client.Rule{PublicKeyTag: "ops", AccountTag: "web"}
	if ruleset.MatchedKeys(pks, r, now) != 1 || ruleset.MatchedAccounts(accounts, r) != 1 {
		t.Fatal("counts")
	}
	if got := ruleset.KeyText(client.Rule{}, pks); got != i18n.T("rules.all_keys") {
		t.Fatalf("all keys %q", got)
	}
	if got := ruleset.AccountText(client.Rule{AccountId: 99}, accounts); got != "#99" {
		t.Fatalf("unknown account %q", got)
	}
}
