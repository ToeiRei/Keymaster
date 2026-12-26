// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/client/testui"
)

// TestQueries pins the calls: the list reads all rules at once, saving writes
// the account and its tags, reading the stored secret for the empty
// passphrase.
func TestQueries(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.AccessFixture(t, base)
	c := testui.NewRecorder(base)
	s := &store{cl: c}
	rs, err := s.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListPublicKeys": 1, "ListConnectorKeys": 1, "ListAccounts": 1, "ListAccountsDirty": 1, "ListRules": 1, "ListTags": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("list calls %v, want %v", testui.Counts(calls), want)
	}
	i := slices.IndexFunc(rs, func(r record) bool { return r.account.Id == f.Accounts["a1"].Id })
	r := rs[i]
	saved, err := s.update(ctx, r.account.Id, toUpdate(r))
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"WithTransaction": 1, "ConnectorSecretFields": 1, "GetAccount": 1, "UpdateAccount": 1, "SetAccountTags": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("update calls %v, want %v", testui.Counts(calls), want)
	}
	if saved.account.Id != r.account.Id {
		t.Fatalf("saved record %+v", saved)
	}
}
