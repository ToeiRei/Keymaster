// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/tui/next/links"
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
	for _, r := range rs {
		active, err := cl.ListPublicKeysLinkedToAccount(ctx, r.account.Id, false)
		if err != nil {
			t.Fatal(err)
		}
		all, err := cl.ListPublicKeysLinkedToAccount(ctx, r.account.Id, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.activeKeys != len(active) || r.totalKeys != len(all) {
			t.Errorf("%s: %d/%d, client %d/%d", r.account.Host, r.activeKeys, r.totalKeys, len(active), len(all))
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
	want = map[string]int{"WithTransaction": 1, "UpdateAccount": 1, "SetLinksForAccount": 1}
	if !testui.SameCounts(calls, want) {
		t.Fatalf("update calls %v, want %v", testui.Counts(calls), want)
	}
	if got, want := testui.LinkSets(calls), []any{links.Expiries(d.Keys)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("links set %v, want %v", got, want)
	}
	if saved.account.Id != r.account.Id {
		t.Fatalf("saved record %+v", saved)
	}
}

// TestSetKeys pins the changes of the keys checkbox page.
func TestSetKeys(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.LinkFixture(t, base)
	c := testui.NewRecorder(base)
	a, add, remove := f.Accounts["a1"].Id, f.Keys["no links"].Id, f.Keys["live links"].Id
	ls, err := base.ListLinksForAccount(ctx, a, true)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[client.PublicKeyId]time.Time{add: {}}
	for _, l := range ls {
		if l.PublicKeyId != remove {
			keys[l.PublicKeyId] = l.ExpiresAt // kept with its expiry
		}
	}
	if err := setKeys(ctx, c, a, []int{int(add)}, []int{int(remove)}); err != nil {
		t.Fatal(err)
	}
	if got, want := testui.LinkSets(c.Take()), []any{keys}; !reflect.DeepEqual(got, want) {
		t.Fatalf("links set %v, want %v", got, want)
	}
	if err := setKeys(ctx, c, a, nil, nil); err != nil || len(c.Take()) != 0 {
		t.Fatalf("nothing to change: %v", err)
	}
}
