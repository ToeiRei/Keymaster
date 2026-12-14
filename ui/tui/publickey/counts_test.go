// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"slices"
	"testing"
	"time"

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
	k := &store{cl: cl}
	rs, err := k.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != len(f.Keys) {
		t.Fatalf("%d records, want %d", len(rs), len(f.Keys))
	}
	live, err := cl.ListRules(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	every, err := cl.ListRules(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		match := func(rule client.Rule) bool { return rule.MatchesKey(r.key) }
		if n, m := countMatching(live, match), countMatching(every, match); r.activeRules != n || r.totalRules != m {
			t.Errorf("%q rules: %d/%d, client %d/%d", r.key.Comment, r.activeRules, r.totalRules, n, m)
		}
		active, err := cl.ListAccountsLinkedToPublicKey(ctx, r.key.Id, false)
		if err != nil {
			t.Fatal(err)
		}
		all, err := cl.ListAccountsLinkedToPublicKey(ctx, r.key.Id, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.activeAccounts != len(active) || r.totalAccounts != len(all) {
			t.Errorf("%q: %d/%d, client %d/%d", r.key.Comment, r.activeAccounts, r.totalAccounts, len(active), len(all))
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
// the key and its tags.
func TestQueries(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.AccessFixture(t, base)
	c := testui.NewRecorder(base)
	k := &store{cl: c}
	rs, err := k.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListAccounts": 1, "ListPublicKeys": 1, "ListRules": 1, "ListTags": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("list calls %v, want %v", testui.Counts(calls), want)
	}
	i := slices.IndexFunc(rs, func(r record) bool { return r.key.Id == f.Keys["live links"].Id })
	r := rs[i]
	if _, err := k.update(ctx, r.key.Id, toUpdate(r)); err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"WithTransaction": 1, "UpdatePublicKey": 1, "SetPublicKeyTags": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("update calls %v, want %v", testui.Counts(calls), want)
	}

	authorized, _ := testui.NewKey(t)
	ak, err := parseKey(authorized + " new@host")
	if err != nil {
		t.Fatal(err)
	}
	created, err := k.create(ctx, createData{ak, "", "", time.Time{}, nil})
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"WithTransaction": 1, "CreatePublicKey": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("create calls %v, want %v", testui.Counts(calls), want)
	}
	if created.key.Id == 0 || created.key.Comment != "new@host" {
		t.Fatalf("created record %+v", created)
	}
}
