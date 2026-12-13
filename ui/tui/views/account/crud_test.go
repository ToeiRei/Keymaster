// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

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
	if len(records) != len(f.Accounts) {
		t.Fatalf("got %d records, want %d", len(records), len(f.Accounts))
	}

	count := func(n int, err error) int {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, record := range records {
		activeLinks, err := c.ListLinksForAccount(ctx, record.account.Id, false)
		allLinks, err2 := c.ListLinksForAccount(ctx, record.account.Id, true)
		activeKeys, err3 := c.ListPublicKeysLinkedToAccount(ctx, record.account.Id, false)
		allKeys, err4 := c.ListPublicKeysLinkedToAccount(ctx, record.account.Id, true)
		isDirty, err5 := c.IsAccountDirty(ctx, record.account)
		if err5 != nil {
			t.Fatal(err5)
		}
		want := recordT{
			record.account,
			isDirty,
			count(len(activeLinks), err),
			count(len(activeKeys), err3),
			count(len(allLinks), err2),
			count(len(allKeys), err4),
		}
		if !sameRecord(record, want) {
			t.Errorf("%s: got %+v, want %+v", record.account.Host, counts(record), counts(want))
		}

		single, err := loadRecord(ctx, c, record.account)
		if err != nil {
			t.Fatal(err)
		}
		if !sameRecord(single, want) {
			t.Errorf("%s single: got %+v, want %+v", record.account.Host, counts(single), counts(want))
		}
	}
}

func counts(r recordT) [5]any {
	return [5]any{r.isDirty, r.activeLinkCount, r.activeLinkedPublicKeyCount, r.totalLinkCount, r.totalLinkedPublicKeyCount}
}

func sameRecord(a, b recordT) bool {
	return a.account.Id == b.account.Id && counts(a) == counts(b)
}

// TestListRecordsQueries makes sure listing reads the keys once and the links
// once per account, instead of two link and two key calls per account.
func TestListRecordsQueries(t *testing.T) {
	base := testui.NewClient()
	f := testui.LinkFixture(t, base)
	c := testui.NewRecorder(base)
	if _, err := listRecords(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	n := len(f.Accounts)
	want := map[string]int{"ListAccounts": 1, "ListPublicKeys": 1, "ListLinksForAccount": n, "IsAccountDirty": n}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("got calls %v, want %v", testui.Counts(calls), want)
	}
}

// TestSetKeys checks that the keys checkbox page changes only the links it
// names, in one call, and keeps the others with their expiry, also those to
// global keys the page does not show.
func TestSetKeys(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.LinkFixture(t, base)
	soon := time.Now().Add(time.Hour).Truncate(time.Second)
	if _, err := base.CreateLink(ctx, f.Accounts["a1"].Id, f.Keys["global live"].Id, soon); err != nil {
		t.Fatal(err)
	}
	account, add, remove := f.Accounts["a1"].Id, f.Keys["no links"].Id, f.Keys["live links"].Id
	before, err := base.ListLinksForAccount(ctx, account, true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[client.PublicKeyId]time.Time{add: {}}
	for _, l := range before {
		if l.PublicKeyId != remove {
			want[l.PublicKeyId] = l.ExpiresAt
		}
	}

	c := testui.NewRecorder(base)
	if err := setKeys(ctx, c, account, []int{int(add)}, []int{int(remove)}); err != nil {
		t.Fatal(err)
	}
	if calls := c.Take(); !testui.SameCounts(calls, map[string]int{"WithTransaction": 1, "ListLinksForAccount": 1, "SetLinksForAccount": 1}) {
		t.Fatalf("calls %v", testui.Counts(calls))
	}
	after, err := base.ListLinksForAccount(ctx, account, true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[client.PublicKeyId]time.Time{}
	for _, l := range after {
		got[l.PublicKeyId] = l.ExpiresAt
	}
	if !maps.EqualFunc(got, want, time.Time.Equal) {
		t.Fatalf("links %v, want %v", got, want)
	}
}
