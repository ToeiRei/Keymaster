// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
)

func TestAddPublicKeyStoresTagsAndRule(t *testing.T) {
	ctx := context.Background()
	cl := testui.NewClient()
	authorized, _ := testui.NewKey(t)
	parts := strings.Fields(authorized)
	pk, err := client.AddPublicKey(ctx, cl, client.NewPublicKey{parts[0], parts[1], "ops@host", "", time.Time{}, []string{"ops"}, true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := cl.GetPublicKey(ctx, pk.Id)
	if err != nil || got.Comment != "ops@host" || !slices.Equal(got.Tags, []string{"ops"}) {
		t.Fatalf("stored %+v, %v", got, err)
	}
	rules, err := cl.ListRules(ctx, true)
	if err != nil || !slices.ContainsFunc(rules, func(r client.Rule) bool { return r.PublicKeyId == pk.Id && r.AllAccounts() }) {
		t.Fatalf("no rule for all accounts in %+v, %v", rules, err)
	}

	edited, err := client.EditPublicKey(ctx, cl, pk.Id, "ops2", "desc", time.Time{}, nil)
	if err != nil || edited.Comment != "ops2" {
		t.Fatalf("edited %+v, %v", edited, err)
	}
	if got, _ := cl.GetPublicKey(ctx, pk.Id); len(got.Tags) != 0 {
		t.Fatalf("tags kept: %v", got.Tags)
	}
}
