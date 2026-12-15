// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// TestOpen_SQLiteChecksForeignKeys checks that the client's connections
// refuse a tag of a missing key and delete a key's tags with it, on a file
// and in memory.
func TestOpen_SQLiteChecksForeignKeys(t *testing.T) {
	for name, dsn := range map[string]string{
		"file":                  filepath.Join(t.TempDir(), "keymaster.db"),
		"memory":                ":memory:",
		"file turning them off": filepath.Join(t.TempDir(), "keymaster.db") + "?_foreign_keys=0",
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			bunDB, _, closeDB, err := Open(ctx, "sqlite", dsn)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = closeDB(ctx) })

			if _, err := bunDB.ExecContext(ctx, `INSERT INTO public_key_tags (public_key_id, tag) VALUES (9, 'gone')`); err == nil {
				t.Fatal("a tag of a missing key was inserted")
			}
			for _, query := range []string{
				`INSERT INTO public_keys (id, algorithm, data, comment) VALUES (1, 'ssh-ed25519', 'a', 'a')`,
				`INSERT INTO public_key_tags (public_key_id, tag) VALUES (1, 'ops')`,
				`DELETE FROM public_keys WHERE id = 1`,
			} {
				if _, err := bunDB.ExecContext(ctx, query); err != nil {
					t.Fatalf("%s: %v", query, err)
				}
			}
			var n int
			if err := bunDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public_key_tags`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("tags left after deleting their key: %d, %v", n, err)
			}
		})
	}
}

// TestWithForeignKeys checks that the setting replaces every way a DSN can
// set foreign_keys, whichever way round.
func TestWithForeignKeys(t *testing.T) {
	for _, query := range []string{
		"",
		"?_pragma=busy_timeout(5000)",
		"?_pragma=foreign_keys(1)",
		"?_pragma=foreign_keys(0)",
		"?_pragma=FOREIGN_KEYS = off&_pragma=journal_mode(WAL)",
		"?_pragma=foreign_keys=on",
		"?_foreign_keys=1",
		"?_foreign_keys=0",
		"?_fk=true",
		"?_fk=false&_foreign_keys=1",
	} {
		for _, on := range []bool{true, false} {
			dsn, err := withForeignKeys(filepath.Join(t.TempDir(), "keymaster.db")+query, on)
			if err != nil {
				t.Fatalf("%q: %v", query, err)
			}
			conn, err := sql.Open("sqlite", dsn)
			if err != nil {
				t.Fatal(err)
			}
			var got bool
			if err := conn.QueryRow("PRAGMA foreign_keys").Scan(&got); err != nil {
				t.Fatalf("%q: %v", dsn, err)
			}
			if got != on {
				t.Errorf("%q with foreign keys %v: they are %v", query, on, got)
			}
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
}
