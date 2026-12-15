// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// TestAccountPortUnique_AllowsAUserOnTwoPorts checks that the rebuild keeps
// ids, the sequence, tags and rules, and that the key now includes the port.
func TestAccountPortUnique_AllowsAUserOnTwoPorts(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateAll(t, db)
	if err := accountPortUniqueDown(ctx, db); err != nil {
		t.Fatalf("down: %v", err)
	}
	exec(t, db, `INSERT INTO accounts (id, username, host) VALUES (1, 'git', 'forge'), (5, 'gone', 'forge')`)
	exec(t, db, `DELETE FROM accounts WHERE id = 5`)
	exec(t, db, `INSERT INTO account_tags (account_id, tag) VALUES (1, 'prod')`)
	exec(t, db, `INSERT INTO rules (id, public_key_tag, account_id, account_tag) VALUES (1, 'ops', 1, '')`)
	if _, err := db.Exec(`INSERT INTO accounts (username, host, port) VALUES ('git', 'forge', 2222)`); err == nil {
		t.Fatal("before the migration, a second port for git@forge was accepted")
	}

	if err := accountPortUniqueUp(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	exec(t, db, `INSERT INTO accounts (username, host, port) VALUES ('git', 'forge', 2222)`)
	if got := ints(t, db, `SELECT id FROM accounts ORDER BY id`); !slices.Equal(got, []int{1, 6}) {
		t.Errorf("account ids = %v, want [1 6]: ids kept, deleted ids not reused", got)
	}
	if _, err := db.Exec(`INSERT INTO accounts (username, host, port) VALUES ('git', 'forge', 22)`); err == nil {
		t.Error("a second git@forge:22 was accepted")
	}
	if got := ints(t, db, `SELECT account_id FROM account_tags`); !slices.Equal(got, []int{1}) {
		t.Errorf("account tags = %v, want [1]", got)
	}
	if got := ints(t, db, `SELECT account_id FROM rules`); !slices.Equal(got, []int{1}) {
		t.Errorf("rules = %v, want [1]", got)
	}

	exec(t, db, `PRAGMA foreign_keys = ON`)
	exec(t, db, `DELETE FROM accounts WHERE id = 1`)
	if got := ints(t, db, `SELECT COUNT(*) FROM rules`); !slices.Equal(got, []int{0}) {
		t.Errorf("rules after deleting their account = %v, want none: the foreign key must still hold", got)
	}
}

// TestAccountPortUnique_DownRefusesTwoPorts checks that a rollback fails while
// a user and host have accounts on two ports, and works once they do not.
func TestAccountPortUnique_DownRefusesTwoPorts(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateAll(t, db)
	exec(t, db, `INSERT INTO accounts (id, username, host, port) VALUES (1, 'git', 'forge', 22), (2, 'git', 'forge', 2222)`)

	if err := accountPortUniqueDown(ctx, db); err == nil || !strings.Contains(err.Error(), "several ports") {
		t.Fatalf("down with two ports: %v, want a refusal", err)
	}
	exec(t, db, `DELETE FROM accounts WHERE id = 2`)
	if err := accountPortUniqueDown(ctx, db); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO accounts (username, host, port) VALUES ('git', 'forge', 2222)`); err == nil {
		t.Error("after the rollback, a second port for git@forge was accepted")
	}
}
