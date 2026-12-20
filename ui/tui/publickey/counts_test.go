// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client/testui"
)

// TestQueries pins the calls: the list reads all rules at once, saving writes
// the key and its tags.
func TestQueries(t *testing.T) {
	ctx := context.Background()
	base := testui.NewClient()
	f := testui.AccessFixture(t, base)
	c := testui.NewRecorder(base)
	k := &store{cl: c}
	rs, err := k.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListAccounts": 1, "ListPublicKeys": 1, "ListRules": 1, "ListTags": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("list calls %v, want %v", testui.Counts(calls), want)
	}
	i := slices.IndexFunc(rs, func(r record) bool { return r.key.Id == f.Keys["live grants"].Id })
	r := rs[i]
	if _, err := k.update(ctx, r.key.Id, toUpdate(r)); err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"WithTransaction": 1, "UpdatePublicKey": 1, "SetPublicKeyTags": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("update calls %v, want %v", testui.Counts(calls), want)
	}

	authorized, _ := testui.NewKey(t)
	ak, err := parseKey(authorized + " new@host")
	if err != nil {
		t.Fatal(err)
	}
	created, err := k.create(ctx, createData{ak, "", "", time.Time{}, nil})
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"WithTransaction": 1, "CreatePublicKey": 1}
	if calls := c.Take(); !testui.SameCounts(calls, want) {
		t.Fatalf("create calls %v, want %v", testui.Counts(calls), want)
	}
	if created.key.Id == 0 || created.key.Comment != "new@host" {
		t.Fatalf("created record %+v", created)
	}
}
