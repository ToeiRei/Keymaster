// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
)

// TestRecordCountsMatchClient compares the counts with what the client calls
// they replace return. testui counts as the real client does (see
// bunrewrite's TestLinkedRecordsMatchTestui).
func TestRecordCountsMatchClient(t *testing.T) {
	ctx := context.Background()
	c := testui.NewClient()
	f := testui.LinkFixture(t, c)

	records, err := listRecords(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != len(f.Keys) {
		t.Fatalf("got %d records, want %d", len(records), len(f.Keys))
	}

	count := func(n int, err error) int {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, record := range records {
		id := record.publicKey.Id
		activeLinks, err := c.ListLinksForPublicKey(ctx, id, false)
		allLinks, err2 := c.ListLinksForPublicKey(ctx, id, true)
		activeAccounts, err3 := c.ListAccountsLinkedToPublicKey(ctx, id, false)
		allAccounts, err4 := c.ListAccountsLinkedToPublicKey(ctx, id, true)
		want := recordT{
			record.publicKey,
			count(len(activeLinks), err),
			count(len(activeAccounts), err3),
			count(len(allLinks), err2),
			count(len(allAccounts), err4),
		}
		if record != want {
			t.Errorf("%q: got %+v, want %+v", record.publicKey.Comment, record, want)
		}

		single, err := loadRecord(ctx, c, record.publicKey)
		if err != nil {
			t.Fatal(err)
		}
		if single != want {
			t.Errorf("%q single: got %+v, want %+v", record.publicKey.Comment, single, want)
		}
	}
}

// TestListRecordsQueries makes sure listing reads the accounts once and the
// links once per key, instead of four link and account calls per key.
func TestListRecordsQueries(t *testing.T) {
	base := testui.NewClient()
	f := testui.LinkFixture(t, base)
	c := testui.NewRecorder(base)
	if _, err := listRecords(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListPublicKeys": 1, "ListAccounts": 1, "ListLinksForPublicKey": len(f.Keys)}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("got calls %v, want %v", testui.Counts(calls), want)
	}
}

// TestSetAccounts checks that the accounts checkbox page changes only the links
// it names, in one call, and keeps the others with their expiry.
func TestSetAccounts(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.LinkFixture(t, base)
	key, add, remove := f.Keys["mixed links"].Id, f.Accounts["bare"].Id, f.Accounts["a1"].Id
	before, err := base.ListLinksForPublicKey(ctx, key, true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[client.AccountId]time.Time{add: {}}
	for _, l := range before {
		if l.AccountId != remove {
			want[l.AccountId] = l.ExpiresAt
		}
	}

	c := testui.NewRecorder(base)
	if err := setAccounts(ctx, c, key, []int{int(add)}, []int{int(remove)}); err != nil {
		t.Fatal(err)
	}
	if calls := c.Take(); !testui.SameCounts(calls, map[string]int{"WithTransaction": 1, "ListLinksForPublicKey": 1, "SetLinksForPublicKey": 1}) {
		t.Fatalf("calls %v", testui.Counts(calls))
	}
	after, err := base.ListLinksForPublicKey(ctx, key, true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[client.AccountId]time.Time{}
	for _, l := range after {
		got[l.AccountId] = l.ExpiresAt
	}
	if !maps.EqualFunc(got, want, time.Time.Equal) {
		t.Fatalf("links %v, want %v", got, want)
	}
}
