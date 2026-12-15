// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

// migrateBefore applies the registered migrations named below name.
func migrateBefore(t *testing.T, db *bun.DB, name string) {
	t.Helper()
	ctx := context.Background()
	ms := migrate.NewMigrations()
	for _, m := range Migrations.Sorted() {
		if m.Name < name {
			ms.Add(m)
		}
	}
	migrator := migrate.NewMigrator(db, ms)
	if err := migrator.Init(ctx); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
}

// accountSchema describes the columns of accounts as SQLite reports them.
func accountSchema(t *testing.T, db *bun.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT name, type, "notnull", COALESCE(dflt_value, ''), pk FROM pragma_table_info('accounts') ORDER BY cid`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name, typ, dflt string
		var notNull, pk int
		if err := rows.Scan(&name, &typ, &notNull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s %s notnull=%d default=%s pk=%d", name, strings.ToUpper(typ), notNull, dflt, pk))
	}
	return out
}

// TestAccountPortUnique_AllowsAUserOnTwoPorts checks that the rebuild keeps
// the columns, ids, the sequence, tags and rules, and that the key now
// includes the port.
func TestAccountPortUnique_AllowsAUserOnTwoPorts(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateBefore(t, db, "00000000000014")
	exec(t, db, `INSERT INTO accounts (id, username, host) VALUES (1, 'git', 'forge'), (5, 'gone', 'forge')`)
	exec(t, db, `DELETE FROM accounts WHERE id = 5`)
	exec(t, db, `INSERT INTO account_tags (account_id, tag) VALUES (1, 'prod')`)
	exec(t, db, `INSERT INTO rules (id, public_key_tag, account_id, account_tag) VALUES (1, 'ops', 1, '')`)
	if _, err := db.Exec(`INSERT INTO accounts (username, host, port) VALUES ('git', 'forge', 2222)`); err == nil {
		t.Fatal("before the migration, a second port for git@forge was accepted")
	}
	before := accountSchema(t, db)

	if err := accountPortUniqueUp(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	if after := accountSchema(t, db); !slices.Equal(after, before) {
		t.Errorf("columns changed:\nbefore %q\nafter  %q", before, after)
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

// Port 0 connected on 22; it becomes 22, so it cannot sit next to a real 22.
func TestAccountPortUnique_PortZeroBecomes22(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateBefore(t, db, "00000000000014")
	exec(t, db, `INSERT INTO accounts (id, username, host, port) VALUES (1, 'root', 'web', 0), (2, 'root', 'mail', 2222)`)

	if err := accountPortUniqueUp(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got := ints(t, db, `SELECT port FROM accounts ORDER BY id`); !slices.Equal(got, []int{22, 2222}) {
		t.Errorf("ports = %v, want [22 2222]", got)
	}
	if _, err := db.Exec(`INSERT INTO accounts (username, host, port) VALUES ('root', 'web', 22)`); err == nil {
		t.Error("a second root@web:22 was accepted")
	}
}

// With every account deleted, the rebuild copies no row; deleted ids must
// still not come back.
func TestAccountPortUnique_KeepsTheSequenceOfAnEmptyTable(t *testing.T) {
	ctx := context.Background()
	db := openMemBunDB(t)
	migrateBefore(t, db, "00000000000014")
	exec(t, db, `INSERT INTO accounts (id, username, host) VALUES (5, 'gone', 'forge')`)
	exec(t, db, `DELETE FROM accounts`)
	if err := accountPortUniqueUp(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	exec(t, db, `INSERT INTO accounts (username, host) VALUES ('git', 'forge')`)
	if got := ints(t, db, `SELECT id FROM accounts`); !slices.Equal(got, []int{6}) {
		t.Errorf("new account id = %v, want [6]", got)
	}
}

// TestAccountPortUnique_DownRefusesTwoPorts checks that a rollback fails while
// a user and host have accounts on two ports, and works and reapplies once
// they do not.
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
	if err := accountPortUniqueUp(ctx, db); err != nil {
		t.Fatalf("reapply: %v", err)
	}
	exec(t, db, `INSERT INTO accounts (username, host, port) VALUES ('git', 'forge', 2222)`)
}
