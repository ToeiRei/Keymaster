// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
)

// TestCountsMatchClient compares the counts of the list with the client calls
// they replace. testui counts as the real client does (see bunrewrite's
// TestAccessMatchesTestui).
func TestCountsMatchClient(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	f := testui.AccessFixture(t, cl)
	s := &store{cl: cl}
	rs, err := s.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != len(f.Accounts) {
		t.Fatalf("%d records, want %d", len(rs), len(f.Accounts))
	}
	live, err := cl.ListRules(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	all, err := cl.ListRules(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		active, err := cl.ListPublicKeysLinkedToAccount(ctx, r.account.Id, false)
		if err != nil {
			t.Fatal(err)
		}
		total, err := cl.ListPublicKeysLinkedToAccount(ctx, r.account.Id, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.activeKeys != len(active) || r.totalKeys != len(total) {
			t.Errorf("%s keys: %d/%d, client %d/%d", r.account.Host, r.activeKeys, r.totalKeys, len(active), len(total))
		}
		match := func(rule client.Rule) bool { return rule.MatchesAccount(r.account.Id, r.account.Tags) }
		liveRules, allRules := countMatching(live, match), countMatching(all, match)
		if r.activeRules != liveRules || r.totalRules != allRules {
			t.Errorf("%s rules: %d/%d, client %d/%d", r.account.Host, r.activeRules, r.totalRules, liveRules, allRules)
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

// TestQueries pins the calls: the list reads all rules at once, saving writes
// the account and its tags.
func TestQueries(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.AccessFixture(t, base)
	c := testui.NewRecorder(base)
	s := &store{cl: c}
	rs, err := s.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListPublicKeys": 1, "ListConnectorKeys": 1, "ListAccounts": 1, "ListAccountsDirty": 1, "ListRules": 1, "ListTags": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("list calls %v, want %v", testui.Counts(calls), want)
	}
	i := slices.IndexFunc(rs, func(r record) bool { return r.account.Id == f.Accounts["a1"].Id })
	r := rs[i]
	saved, err := s.update(ctx, r.account.Id, toUpdate(r))
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"WithTransaction": 1, "UpdateAccount": 1, "SetAccountTags": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("update calls %v, want %v", testui.Counts(calls), want)
	}
	if saved.account.Id != r.account.Id {
		t.Fatalf("saved record %+v", saved)
	}
}
