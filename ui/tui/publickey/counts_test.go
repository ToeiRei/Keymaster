// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/tui/links"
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
	for _, r := range rs {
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

// TestQueries pins the calls: the list reads all links and rules at once, saving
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
	want := map[string]int{"ListAccounts": 1, "ListPublicKeys": 1, "ListLinks": 1, "ListRules": 1, "ListTags": 1}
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
	want = map[string]int{"WithTransaction": 1, "UpdatePublicKey": 1, "SetPublicKeyTags": 1, "SetLinksForPublicKey": 1}
	if !testui.SameCounts(calls, want) {
		t.Fatalf("update calls %v, want %v", testui.Counts(calls), want)
	}
	if got, want := testui.LinkSets(calls), []any{links.Expiries(d.Accounts)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("update links set %v, want %v", got, want)
	}

	authorized, _ := testui.NewKey(t)
	ak, err := parseKey(authorized + " new@host")
	if err != nil {
		t.Fatal(err)
	}
	created, err := k.create(ctx, createData{ak, "", "", false, time.Time{}, nil, d.Accounts})
	if err != nil {
		t.Fatal(err)
	}
	calls = c.Take()
	want = map[string]int{"WithTransaction": 1, "CreatePublicKey": 1, "SetLinksForPublicKey": 1}
	if !testui.SameCounts(calls, want) {
		t.Fatalf("create calls %v, want %v", testui.Counts(calls), want)
	}
	if got, want := testui.LinkSets(calls), []any{links.Expiries(d.Accounts)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("create links set %v, want %v", got, want)
	}
	if created.key.Id == 0 || created.key.Comment != "new@host" {
		t.Fatalf("created record %+v", created)
	}
}
