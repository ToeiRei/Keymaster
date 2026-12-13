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
	"testing"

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

	for name, a := range fb.Accounts {
		if a.Id != fu.Accounts[name].Id {
			t.Fatalf("account %s has id %d and %d", name, a.Id, fu.Accounts[name].Id)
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
