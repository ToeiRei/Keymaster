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

// TestAccessMatchesTestui runs the access fixture on this client and on
// testui and compares what the access queries and rules return. The UI tests
// count on testui; this keeps their counts those of the real client.
func TestAccessMatchesTestui(t *testing.T) {
	ctx := context.Background()
	bun, err := bunrewrite.NewDefaultBunClient(log.New(io.Discard, "", 0), "test.keymaster.linked")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bun.Close(ctx) })
	ui := testui.NewClient()
	fb, fu := testui.AccessFixture(t, bun), testui.AccessFixture(t, ui)

	ids := func(n int, err error, list func() []int) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		got := list()
		slices.Sort(got)
		return fmt.Sprint(n, got)
	}
	rules := func(rs []client.Rule, err error) string {
		if err != nil {
			t.Fatal(err)
		}
		for i := range rs {
			rs[i].ExpiresAt = rs[i].ExpiresAt.UTC().Truncate(time.Second)
		}
		return fmt.Sprintf("%+v", rs)
	}
	for _, expired := range []bool{false, true} {
		if b, u := rules(bun.ListRules(ctx, expired)), rules(ui.ListRules(ctx, expired)); b != u {
			t.Errorf("ListRules(%v): bunrewrite %s, testui %s", expired, b, u)
		}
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
			if b, u := accounts(bun.ListAccountsLinkedToPublicKey(ctx, k.Id, expired)), accounts(ui.ListAccountsLinkedToPublicKey(ctx, k.Id, expired)); b != u {
				t.Errorf("ListAccountsLinkedToPublicKey(%s, %v): bunrewrite %s, testui %s", name, expired, b, u)
			}
		}
	}
}

// TestCreateExistingRuleFails checks that both clients refuse a second rule
// for the same keys and accounts.
func TestCreateExistingRuleFails(t *testing.T) {
	ctx := context.Background()
	bun, err := bunrewrite.NewDefaultBunClient(log.New(io.Discard, "", 0), "test.keymaster.linked")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bun.Close(ctx) })
	for _, cl := range []client.Client{bun, testui.NewClient()} {
		f := testui.AccessFixture(t, cl)
		rule := client.Rule{PublicKeyId: f.Keys["live links"].Id, AccountId: f.Accounts["a1"].Id, ExpiresAt: time.Now().Add(time.Hour)}
		if _, err := cl.CreateRule(ctx, rule); err == nil {
			t.Errorf("%T: created a second rule for one key and one account", cl)
		}
	}
}
