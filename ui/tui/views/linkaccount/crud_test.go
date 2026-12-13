// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package linkaccount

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

// fixture returns an account linked to three of four keys, one link expired.
func fixture(t *testing.T) (*testui.Client, client.Account) {
	t.Helper()
	ctx := context.Background()
	c := testui.NewClient()

	_, priv := testui.NewKey(t)
	account, err := c.CreateAccount(ctx, "root", "host.example", 22, "", "ssh", map[string]string{"private_key": priv})
	if err != nil {
		t.Fatal(err)
	}
	for i, expiresAt := range []time.Time{{}, time.Now().Add(-48 * time.Hour), time.Now().Add(48 * time.Hour), {}} {
		pub, _ := testui.NewKey(t)
		publicKey, err := c.CreatePublicKey(ctx, pub, "key"+string(rune('a'+i)), "", false, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if i == 3 {
			continue
		}
		if _, err := c.CreateLink(ctx, account.Id, publicKey.Id, expiresAt); err != nil {
			t.Fatal(err)
		}
	}
	return c, account
}

// TestListRecords compares the list with one key lookup per link, as it was
// read before, both with the batch call and with the fallback when it fails.
func TestListRecords(t *testing.T) {
	ctx := context.Background()
	base, account := fixture(t)

	links, err := base.ListLinksForAccount(ctx, account.Id, true)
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
		"batch": {mock.ClientOverwrites{}, map[string]int{"ListLinksForAccount": 1, "GetPublicKeys": 1}},
		"fallback": {mock.ClientOverwrites{
			GetPublicKeys: func(context.Context, ...client.PublicKeyId) ([]client.PublicKey, error) {
				return nil, errors.New("batch failed")
			},
		}, map[string]int{"ListLinksForAccount": 1, "GetPublicKeys": 1, "GetPublicKey": 3}},
	} {
		t.Run(name, func(t *testing.T) {
			c := testui.NewRecorder(&mock.Client{BaseClient: base, Overwrites: tc.overwrites})

			got, err := listRecords(ctx, c, account)
			if err != nil {
				t.Fatal(err)
			}
			sortRecords(got)
			if !slices.Equal(got, want) {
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
	slices.SortFunc(rs, func(a, b recordT) int { return cmp.Compare(a.link.PublicKeyId, b.link.PublicKeyId) })
}
