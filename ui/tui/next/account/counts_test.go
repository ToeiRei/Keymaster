// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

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
// TestLinkedRecordsMatchTestui).
func TestCountsMatchClient(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	f := testui.LinkFixture(t, cl)
	s := &store{cl: cl}
	rs, err := s.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != len(f.Accounts) {
		t.Fatalf("%d records, want %d", len(rs), len(f.Accounts))
	}
	check := func(what string, r record) {
		t.Helper()
		active, err := cl.ListPublicKeysLinkedToAccount(ctx, r.account.Id, false)
		if err != nil {
			t.Fatal(err)
		}
		all, err := cl.ListPublicKeysLinkedToAccount(ctx, r.account.Id, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.activeKeys != len(active) || r.totalKeys != len(all) {
			t.Errorf("%s %s: %d/%d, client %d/%d", what, r.account.Host, r.activeKeys, r.totalKeys, len(active), len(all))
		}
	}
	for _, r := range rs {
		check("list", r)
	}
	// saving builds the record without reading back; unchanged it must
	// count the same
	for _, r := range rs {
		saved, err := s.update(ctx, r.account.Id, toUpdate(r))
		if err != nil {
			t.Fatal(err)
		}
		check("update", saved)
		if len(saved.links) != len(r.links) {
			t.Errorf("update %s: %d chips, list %d", r.account.Host, len(saved.links), len(r.links))
		}
	}
}

// TestQueries pins the calls: the list reads the links once per account,
// saving reads only the old links it syncs and writes the changes at once.
func TestQueries(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.LinkFixture(t, base)
	c := testui.NewRecorder(base)
	s := &store{cl: c}
	rs, err := s.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListPublicKeys": 1, "ListConnectorKeys": 1, "ListAccounts": 1, "ListAccountsDirty": 1, "ListLinksForAccount": len(f.Accounts)}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("list calls %v, want %v", testui.Counts(calls), want)
	}
	i := slices.IndexFunc(rs, func(r record) bool { return r.account.Id == f.Accounts["a1"].Id })
	r := rs[i]
	d := toUpdate(r)
	d.Keys = d.Keys[1:] // drop a link
	saved, err := s.update(ctx, r.account.Id, d)
	if err != nil {
		t.Fatal(err)
	}
	calls := c.Take()
	want = map[string]int{"WithTransaction": 1, "UpdateAccount": 1, "ListLinksForAccount": 1, "ChangeLinks": 1}
	if !testui.SameCounts(calls, want) {
		t.Fatalf("update calls %v, want %v", testui.Counts(calls), want)
	}
	wantChanges := []client.LinkChange{{client.LinkDelete, r.account.Id, r.links[0].ID, time.Time{}}}
	if got := testui.LinkChanges(calls); !slices.Equal(got, wantChanges) {
		t.Fatalf("link changes %v, want %v", got, wantChanges)
	}
	if saved.account.Id != r.account.Id || len(saved.links) != len(r.links)-1 {
		t.Fatalf("saved record %+v", saved)
	}
}
