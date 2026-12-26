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

func ints(t *testing.T, db *bun.DB, query string) []int {
	t.Helper()
	var values []int
	if err := db.NewRaw(query).Scan(context.Background(), &values); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return values
}

// seedTagsAndRules gives key 1 and account 1 tags and rules, and adds tags
// and rules of key 9 and account 9, which do not exist.
func seedTagsAndRules(t *testing.T, db *bun.DB) {
	exec(t, db, `INSERT INTO public_keys (id, algorithm, data, comment) VALUES (1, 'ssh-ed25519', 'a', 'a')`)
	exec(t, db, `INSERT INTO accounts (id, username, host) VALUES (1, 'root', 'web')`)
	exec(t, db, `INSERT INTO public_key_tags (public_key_id, tag) VALUES (1, 'ops'), (9, 'gone')`)
	exec(t, db, `INSERT INTO account_tags (account_id, tag) VALUES (1, 'prod'), (9, 'gone')`)
	exec(t, db, `INSERT INTO rules (id, public_key_id, public_key_tag, account_id, account_tag) VALUES
		(1, 1, '', 1, ''), (2, NULL, 'ops', NULL, 'prod'), (3, 9, '', NULL, ''), (4, NULL, 'ops', 9, ''), (7, 1, '', NULL, 'prod')`)
}

// TestTagRuleForeignKeys_PurgesOrphansAndCascades checks that tags and rules
// of missing keys and accounts are gone, the others and the rule sequence
// kept, and that deleting a key or account deletes its tags and rules.
func TestTagRuleForeignKeys_PurgesOrphansAndCascades(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateAll(t, db)
	if err := tagRuleForeignKeysDown(ctx, db); err != nil {
		t.Fatalf("down: %v", err)
	}
	seedTagsAndRules(t, db)
	exec(t, db, `DELETE FROM rules WHERE id = 7`)
	if err := tagRuleForeignKeysUp(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}

	if got := ints(t, db, `SELECT public_key_id FROM public_key_tags`); !slices.Equal(got, []int{1}) {
		t.Errorf("key tags = %v, want [1]", got)
	}
	if got := ints(t, db, `SELECT account_id FROM account_tags`); !slices.Equal(got, []int{1}) {
		t.Errorf("account tags = %v, want [1]", got)
	}
	if got := ints(t, db, `SELECT id FROM rules ORDER BY id`); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("rules = %v, want [1 2]", got)
	}
	exec(t, db, `INSERT INTO rules (public_key_tag, account_tag) VALUES ('new', '')`)
	if got := ints(t, db, `SELECT MAX(id) FROM rules`); !slices.Equal(got, []int{8}) {
		t.Errorf("new rule id = %v, want 8: deleted rule ids must not come back", got)
	}

	exec(t, db, `PRAGMA foreign_keys = ON`)
	if _, err := db.Exec(`INSERT INTO public_key_tags (public_key_id, tag) VALUES (9, 'gone')`); err == nil {
		t.Error("a tag of a missing key was inserted")
	}
	exec(t, db, `DELETE FROM public_keys WHERE id = 1`)
	exec(t, db, `DELETE FROM accounts WHERE id = 1`)
	for _, table := range []string{"public_key_tags", "account_tags"} {
		if got := ints(t, db, `SELECT COUNT(*) FROM `+table); !slices.Equal(got, []int{0}) {
			t.Errorf("%s left %v rows after deleting their owner", table, got)
		}
	}
	if got := ints(t, db, `SELECT id FROM rules ORDER BY id`); !slices.Equal(got, []int{2, 8}) {
		t.Errorf("rules after deleting key and account = %v, want the tag rules [2 8]", got)
	}
}

// TestTagRuleForeignKeys_DownDropsThem checks that after a rollback a tag of a
// missing key can be written again, and that the migration applies again.
func TestTagRuleForeignKeys_DownDropsThem(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateAll(t, db)
	if err := tagRuleForeignKeysDown(ctx, db); err != nil {
		t.Fatalf("down: %v", err)
	}
	exec(t, db, `PRAGMA foreign_keys = ON`)
	exec(t, db, `INSERT INTO public_key_tags (public_key_id, tag) VALUES (9, 'gone')`)
	for _, index := range []string{"idx_public_key_tags_tag", "idx_account_tags_tag"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, index).Scan(&n); err != nil || n != 1 {
			t.Errorf("index %s after down: %d, %v", index, n, err)
		}
	}
	exec(t, db, `PRAGMA foreign_keys = OFF`)
	if err := tagRuleForeignKeysUp(ctx, db); err != nil {
		t.Fatalf("reapply: %v", err)
	}
	if got := ints(t, db, `SELECT COUNT(*) FROM public_key_tags`); !slices.Equal(got, []int{0}) {
		t.Errorf("orphan tag survived reapplying: %v", got)
	}
}
