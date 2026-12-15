// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db/legacymigrate"
	"github.com/toeirei/keymaster/v2/client/clienttest"
)

// TestLegacyDatabase_ForeignKeys upgrades a database of the legacy schema,
// whose ids MySQL keeps as INT, and checks that tags are tied to their key.
func TestLegacyDatabase_ForeignKeys(t *testing.T) {
	t.Parallel()
	drivers := map[clienttest.Engine]string{clienttest.SQLite: "sqlite", clienttest.Postgres: "pgx", clienttest.MySQL: "mysql"}
	for _, engine := range clienttest.Engines() {
		t.Run(string(engine), func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			dsn := clienttest.Database(t, engine)
			legacyDSN := dsn
			if engine == clienttest.MySQL {
				// the legacy files hold several statements each
				legacyDSN += "&multiStatements=true"
			}
			conn, err := sql.Open(drivers[engine], legacyDSN)
			if err != nil {
				t.Fatal(err)
			}
			if err := legacymigrate.RunMigrations(conn, string(engine)); err != nil {
				t.Fatalf("legacy migrations: %v", err)
			}
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}

			bunDB, _, closeDB, err := db.Open(ctx, string(engine), dsn)
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			t.Cleanup(func() { _ = closeDB(ctx) })
			if _, err := bunDB.NewRaw(`INSERT INTO public_key_tags (public_key_id, tag) VALUES (9, 'gone')`).Exec(ctx); err == nil {
				t.Fatal("a tag of a missing key was inserted")
			}
			for _, query := range []string{
				`INSERT INTO public_keys (id, algorithm, data, comment) VALUES (1, 'ssh-ed25519', 'a', 'a')`,
				`INSERT INTO public_key_tags (public_key_id, tag) VALUES (1, 'ops')`,
				`DELETE FROM public_keys WHERE id = 1`,
			} {
				if _, err := bunDB.NewRaw(query).Exec(ctx); err != nil {
					t.Fatalf("%s: %v", query, err)
				}
			}
			var n int
			if err := bunDB.NewRaw(`SELECT COUNT(*) FROM public_key_tags`).Scan(ctx, &n); err != nil || n != 0 {
				t.Fatalf("tags left after deleting their key: %d, %v", n, err)
			}
		})
	}
}
