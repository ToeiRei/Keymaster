// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package linkpublickey

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/client/testui"
)

// fixture returns a key linked to three of four accounts, one link expired and
// one account deactivated.
func fixture(t *testing.T) (*testui.Client, client.PublicKey) {
	t.Helper()
	ctx := context.Background()
	c := testui.NewClient()

	pub, _ := testui.NewKey(t)
	publicKey, err := c.CreatePublicKey(ctx, pub, "key", "", false, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for i, expiresAt := range []time.Time{{}, time.Now().Add(-48 * time.Hour), time.Now().Add(48 * time.Hour), {}} {
		_, priv := testui.NewKey(t)
		account, err := c.CreateAccount(ctx, "root", "host"+string(rune('a'+i))+".example", 22, "", "ssh", map[string]string{"private_key": priv})
		if err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			if _, err := c.SetAccountActive(ctx, account.Id, false); err != nil {
				t.Fatal(err)
			}
		}
		if i == 3 {
			continue
		}
		if _, err := c.CreateLink(ctx, account.Id, publicKey.Id, expiresAt); err != nil {
			t.Fatal(err)
		}
	}
	return c, publicKey
}

// sameRecords compares the shown fields; the account itself is not compared
// with ==, its connector secret need not be comparable.
func sameRecords(a, b []recordT) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.link != y.link || x.account.Id != y.account.Id || x.account.String() != y.account.String() ||
			x.account.IsActive != y.account.IsActive || x.account.Connector != y.account.Connector {
			return false
		}
	}
	return true
}

// TestListRecords compares the list with one account lookup per link, as it
// was read before, both with the batch call and with the fallback when it
// fails.
func TestListRecords(t *testing.T) {
	ctx := context.Background()
	base, publicKey := fixture(t)

	links, err := base.ListLinksForPublicKey(ctx, publicKey.Id, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 3 {
		t.Fatalf("fixture has %d links, want 3", len(links))
	}
	want := make([]recordT, len(links))
	for i, link := range links {
		if want[i], err = linkToRecord(ctx, base, link); err != nil {
			t.Fatal(err)
		}
	}
	sortRecords(want)

	for name, tc := range map[string]struct {
		overwrites mock.ClientOverwrites
		calls      map[string]int
	}{
		"batch": {mock.ClientOverwrites{}, map[string]int{"ListLinksForPublicKey": 1, "GetAccounts": 1}},
		"fallback": {mock.ClientOverwrites{
			GetAccounts: func(context.Context, ...client.AccountId) ([]client.Account, error) {
				return nil, errors.New("batch failed")
			},
		}, map[string]int{"ListLinksForPublicKey": 1, "GetAccounts": 1, "GetAccount": 3}},
	} {
		t.Run(name, func(t *testing.T) {
			c := testui.NewRecorder(&mock.Client{BaseClient: base, Overwrites: tc.overwrites})

			got, err := listRecords(ctx, c, publicKey)
			if err != nil {
				t.Fatal(err)
			}
			sortRecords(got)
			if !sameRecords(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			if calls := c.Take(); !testui.SameCounts(calls, tc.calls) {
				t.Fatalf("got calls %v, want %v", testui.Counts(calls), tc.calls)
			}
		})
	}
}

// sortRecords orders by id; testui lists links in map order.
func sortRecords(rs []recordT) {
	slices.SortFunc(rs, func(a, b recordT) int { return cmp.Compare(a.link.AccountId, b.link.AccountId) })
}
