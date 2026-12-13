// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"fmt"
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
	k := &store{cl: cl}
	rs, err := k.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != len(f.Keys) {
		t.Fatalf("%d records, want %d", len(rs), len(f.Keys))
	}
	check := func(what string, r record) {
		t.Helper()
		active, err := cl.ListAccountsLinkedToPublicKey(ctx, r.key.Id, false)
		if err != nil {
			t.Fatal(err)
		}
		all, err := cl.ListAccountsLinkedToPublicKey(ctx, r.key.Id, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.activeAccounts != len(active) || r.totalAccounts != len(all) {
			t.Errorf("%s %q: %d/%d, client %d/%d", what, r.key.Comment, r.activeAccounts, r.totalAccounts, len(active), len(all))
		}
	}
	for _, r := range rs {
		check("list", r)
	}
	// saving builds the record without reading back; unchanged it must
	// count the same
	for _, r := range rs {
		saved, err := k.update(ctx, r.key.Id, toUpdate(r))
		if err != nil {
			t.Fatal(err)
		}
		check("update", saved)
		if len(saved.links) != len(r.links) {
			t.Errorf("update %q: %d chips, list %d", r.key.Comment, len(saved.links), len(r.links))
		}
	}
}

// TestQueries pins the calls: the list reads the links once per key, saving
// reads only the old links it syncs and writes the changes at once.
func TestQueries(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.LinkFixture(t, base)
	c := testui.NewRecorder(base)
	k := &store{cl: c}
	rs, err := k.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListAccounts": 1, "ListPublicKeys": 1, "ListLinksForPublicKey": len(f.Keys)}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("list calls %v, want %v", testui.Counts(calls), want)
	}
	i := slices.IndexFunc(rs, func(r record) bool { return r.key.Id == f.Keys["live links"].Id })
	r := rs[i]
	d := toUpdate(r)
	d.Accounts = d.Accounts[:1] // drop a link
	if _, err := k.update(ctx, r.key.Id, d); err != nil {
		t.Fatal(err)
	}
	calls := c.Take()
	want = map[string]int{"WithTransaction": 1, "UpdatePublicKey": 1, "ListLinksForPublicKey": 1, "ChangeLinks": 1}
	if !testui.SameCounts(calls, want) {
		t.Fatalf("update calls %v, want %v", testui.Counts(calls), want)
	}
	wantChanges := []client.LinkChange{{client.LinkDelete, r.links[1].ID, r.key.Id, time.Time{}}}
	if got := testui.LinkChanges(calls); !slices.Equal(got, wantChanges) {
		t.Fatalf("update link changes %v, want %v", got, wantChanges)
	}

	authorized, _ := testui.NewKey(t)
	ak, err := parseKey(authorized + " new@host")
	if err != nil {
		t.Fatal(err)
	}
	created, err := k.create(ctx, createData{ak, "", "", false, time.Time{}, d.Accounts})
	if err != nil {
		t.Fatal(err)
	}
	calls = c.Take()
	want = map[string]int{"WithTransaction": 1, "CreatePublicKey": 1, "ChangeLinks": 1}
	if !testui.SameCounts(calls, want) {
		t.Fatalf("create calls %v, want %v", testui.Counts(calls), want)
	}
	wantChanges = []client.LinkChange{{client.LinkCreate, d.Accounts[0].ID, created.key.Id, d.Accounts[0].Expires}}
	if got := testui.LinkChanges(calls); !slices.Equal(got, wantChanges) {
		t.Fatalf("create link changes %v, want %v", got, wantChanges)
	}
	if created.key.Id == 0 || created.key.Comment != "new@host" || len(created.links) != 1 || fmt.Sprint(created.activeAccounts, created.totalAccounts) != "1 1" {
		t.Fatalf("created record %+v", created)
	}
}
