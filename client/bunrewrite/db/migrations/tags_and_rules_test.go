// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"slices"
	"testing"

	"github.com/uptrace/bun"
)

func publicKeyColumns(t *testing.T, db *bun.DB) []string {
	t.Helper()
	var columns []string
	if err := db.NewRaw("SELECT name FROM pragma_table_info('public_keys')").Scan(context.Background(), &columns); err != nil {
		t.Fatal(err)
	}
	return columns
}

// TestTagsAndRules_GlobalKeysBecomeRules checks that every global key gets a
// rule for all accounts without expiry, other keys none, and the flag is gone.
func TestTagsAndRules_GlobalKeysBecomeRules(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	seedCutoverSchema(t, db)
	exec(t, db, `INSERT INTO public_keys (id, algorithm, data, comment, is_global, expires_at) VALUES
		(1, 'ssh-ed25519', 'a', 'global', true, NULL),
		(2, 'ssh-ed25519', 'b', 'local', false, NULL),
		(3, 'ssh-ed25519', 'c', 'global expiring', true, '2030-01-01')`)

	migrateAll(t, db)

	if slices.Contains(publicKeyColumns(t, db), "is_global") {
		t.Fatal("is_global survived the migration")
	}
	var rules []tagsRule
	if err := db.NewSelect().Model(&rules).Order("id").Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 {
		t.Fatalf("rules = %+v, want one per global key", rules)
	}
	for i, id := range []int64{1, 3} {
		r := rules[i]
		if r.PublicKeyID.Int64 != id || r.PublicKeyTag != "" || r.AccountID.Valid || r.AccountTag != "" || r.ExpiresAt.Valid {
			t.Errorf("rule %d = %+v, want key %d for all accounts, no expiry", i, r, id)
		}
	}
	for _, table := range []string{"public_key_tags", "account_tags", "rules", "tags"} {
		if !tableExists(t, db, table) {
			t.Errorf("table %s missing", table)
		}
	}
}

// TestTagsAndRules_DownRestoresGlobalKeys rolls back and checks the keys of
// never-expiring all-accounts rules are global again and the new tables are
// gone.
func TestTagsAndRules_DownRestoresGlobalKeys(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateAll(t, db)
	exec(t, db, `INSERT INTO public_keys (id, algorithm, data, comment) VALUES (1, 'ssh-ed25519', 'a', 'a'), (2, 'ssh-ed25519', 'b', 'b'), (3, 'ssh-ed25519', 'c', 'c')`)
	exec(t, db, `INSERT INTO rules (public_key_id, public_key_tag, account_tag) VALUES (1, '', ''), (2, '', 'os:debian')`)
	exec(t, db, `INSERT INTO rules (public_key_tag, account_tag) VALUES ('mine', '')`)
	// a global flag cannot expire: the key must not reach all accounts forever
	exec(t, db, `INSERT INTO rules (public_key_id, public_key_tag, account_tag, expires_at) VALUES (3, '', '', '2020-01-01')`)

	if err := tagsAndRulesDown(ctx, db); err != nil {
		t.Fatalf("down: %v", err)
	}
	var global []int
	if err := db.NewRaw("SELECT id FROM public_keys WHERE is_global = ? ORDER BY id", true).Scan(ctx, &global); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(global, []int{1}) {
		t.Fatalf("global keys after down = %v, want [1]", global)
	}
	for _, table := range []string{"public_key_tags", "account_tags", "rules", "tags"} {
		if tableExists(t, db, table) {
			t.Errorf("table %s survived the rollback", table)
		}
	}
	if err := tagsAndRulesUp(ctx, db); err != nil {
		t.Fatalf("reapply: %v", err)
	}
	var keys []int
	if err := db.NewRaw("SELECT public_key_id FROM rules ORDER BY id").Scan(ctx, &keys); err != nil || !slices.Equal(keys, []int{1}) {
		t.Fatalf("rules after reapply = %v, %v", keys, err)
	}
}
