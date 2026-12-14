// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"context"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite"
	"github.com/toeirei/keymaster/v2/client/testui"
)

// TestLinkedRecordsMatchTestui runs the link fixture on this client and on
// testui and compares what the link queries return. The UI tests count links
// on testui; this keeps their counts those of the real client.
func TestLinkedRecordsMatchTestui(t *testing.T) {
	ctx := context.Background()
	bun, err := bunrewrite.NewDefaultBunClient(log.New(io.Discard, "", 0), "test.keymaster.linked")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bun.Close(ctx) })
	ui := testui.NewClient()
	fb, fu := testui.LinkFixture(t, bun), testui.LinkFixture(t, ui)

	ids := func(n int, err error, list func() []int) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		got := list()
		slices.Sort(got)
		return fmt.Sprint(n, got)
	}
	links := func(ls []client.Link, err error) string {
		return ids(len(ls), err, func() []int {
			var out []int
			for _, l := range ls {
				out = append(out, int(l.AccountId)*10000+int(l.PublicKeyId))
			}
			return out
		})
	}
	keys := func(ks []client.PublicKey, err error) string {
		return ids(len(ks), err, func() []int {
			var out []int
			for _, k := range ks {
				out = append(out, int(k.Id))
			}
			return out
		})
	}
	accounts := func(as []client.Account, err error) string {
		return ids(len(as), err, func() []int {
			var out []int
			for _, a := range as {
				out = append(out, int(a.Id))
			}
			return out
		})
	}

	access := func(as []client.Access, err error) string {
		if err != nil {
			return "error"
		}
		var out []string
		for _, a := range as {
			var via []string
			for _, v := range a.Via {
				via = append(via, fmt.Sprintf("%d@%s", v.Rule, v.ExpiresAt.UTC().Format(time.RFC3339)))
			}
			out = append(out, fmt.Sprintf("%d@%s all=%v via=%v", a.PublicKey.Id, a.ExpiresAt.UTC().Format(time.RFC3339), a.AllAccounts, via))
		}
		return strings.Join(out, "; ")
	}

	for name, a := range fb.Accounts {
		if a.Id != fu.Accounts[name].Id {
			t.Fatalf("account %s has id %d and %d", name, a.Id, fu.Accounts[name].Id)
		}
		if b, u := access(bun.ListAccountAccess(ctx, a.Id)), access(ui.ListAccountAccess(ctx, a.Id)); b != u {
			t.Errorf("ListAccountAccess(%s): bunrewrite %s, testui %s", name, b, u)
		}
		for _, expired := range []bool{false, true} {
			if b, u := links(bun.ListLinksForAccount(ctx, a.Id, expired)), links(ui.ListLinksForAccount(ctx, a.Id, expired)); b != u {
				t.Errorf("ListLinksForAccount(%s, %v): bunrewrite %s, testui %s", name, expired, b, u)
			}
			if b, u := keys(bun.ListPublicKeysLinkedToAccount(ctx, a.Id, expired)), keys(ui.ListPublicKeysLinkedToAccount(ctx, a.Id, expired)); b != u {
				t.Errorf("ListPublicKeysLinkedToAccount(%s, %v): bunrewrite %s, testui %s", name, expired, b, u)
			}
		}
	}
	for name, k := range fb.Keys {
		if k.Id != fu.Keys[name].Id {
			t.Fatalf("key %s has id %d and %d", name, k.Id, fu.Keys[name].Id)
		}
		for _, expired := range []bool{false, true} {
			if b, u := links(bun.ListLinksForPublicKey(ctx, k.Id, expired)), links(ui.ListLinksForPublicKey(ctx, k.Id, expired)); b != u {
				t.Errorf("ListLinksForPublicKey(%s, %v): bunrewrite %s, testui %s", name, expired, b, u)
			}
			if b, u := accounts(bun.ListAccountsLinkedToPublicKey(ctx, k.Id, expired)), accounts(ui.ListAccountsLinkedToPublicKey(ctx, k.Id, expired)); b != u {
				t.Errorf("ListAccountsLinkedToPublicKey(%s, %v): bunrewrite %s, testui %s", name, expired, b, u)
			}
		}
	}
}

// TestSetLinksMatchesTestui sets the same links on this client and on testui:
// both must end with the same links.
func TestSetLinksMatchesTestui(t *testing.T) {
	ctx := context.Background()
	soon := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	for _, tc := range []struct {
		name string
		// set sets the links of one account or key of f.
		set func(cl client.Client, f testui.Fixture) error
	}{
		{"account", func(cl client.Client, f testui.Fixture) error {
			return cl.SetLinksForAccount(ctx, f.Accounts["a1"].Id, map[client.PublicKeyId]time.Time{
				f.Keys["no links"].Id: soon, f.Keys["live links"].Id: soon, f.Keys["mixed links"].Id: {},
			})
		}},
		{"account none", func(cl client.Client, f testui.Fixture) error {
			return cl.SetLinksForAccount(ctx, f.Accounts["a2"].Id, nil)
		}},
		{"key", func(cl client.Client, f testui.Fixture) error {
			return cl.SetLinksForPublicKey(ctx, f.Keys["mixed links"].Id, map[client.AccountId]time.Time{
				f.Accounts["bare"].Id: {}, f.Accounts["a2"].Id: soon, f.Accounts["a1"].Id: {},
			})
		}},
		{"key none", func(cl client.Client, f testui.Fixture) error {
			return cl.SetLinksForPublicKey(ctx, f.Keys["expired key linked"].Id, nil)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bun, err := bunrewrite.NewDefaultBunClient(log.New(io.Discard, "", 0), "test.keymaster.linked")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = bun.Close(ctx) })
			var results []string
			for _, cl := range []client.Client{bun, testui.NewClient()} {
				f := testui.LinkFixture(t, cl)
				if err := tc.set(cl, f); err != nil {
					t.Fatalf("%T: %v", cl, err)
				}
				var result string
				for _, name := range []string{"a1", "a2", "off", "bare"} {
					ls, err := cl.ListLinksForAccount(ctx, f.Accounts[name].Id, true)
					if err != nil {
						t.Fatal(err)
					}
					var links []string
					for _, l := range ls {
						links = append(links, fmt.Sprint(l.PublicKeyId, " ", l.ExpiresAt.UTC().Format(time.RFC3339)))
					}
					slices.Sort(links)
					result += fmt.Sprintf(" %s%q", name, links)
				}
				results = append(results, result)
			}
			if results[0] != results[1] {
				t.Errorf("bunrewrite: %s\ntestui:     %s", results[0], results[1])
			}
		})
	}
}

// TestCreateExistingLinkFails checks that both clients refuse to create a
// link twice.
func TestCreateExistingLinkFails(t *testing.T) {
	ctx := context.Background()
	bun, err := bunrewrite.NewDefaultBunClient(log.New(io.Discard, "", 0), "test.keymaster.linked")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bun.Close(ctx) })
	for _, cl := range []client.Client{bun, testui.NewClient()} {
		f := testui.LinkFixture(t, cl)
		if _, err := cl.CreateLink(ctx, f.Accounts["a1"].Id, f.Keys["live links"].Id, time.Time{}); err == nil {
			t.Errorf("%T: created an existing link", cl)
		}
	}
}
