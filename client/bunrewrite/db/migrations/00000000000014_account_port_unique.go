// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"fmt"
	"strings"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

func init() {
	Migrations.MustRegister(accountPortUniqueUp, accountPortUniqueDown)
}

// accountPortUniqueUp makes accounts unique by user, host and port, so one
// host can carry the same user on two SSH servers (e.g. Gitea's own sshd).
func accountPortUniqueUp(ctx context.Context, db *bun.DB) error {
	return setAccountUnique(ctx, db, []string{"username", "host", "port"})
}

// accountPortUniqueDown goes back to user and host. It fails while two
// accounts differ only by port.
func accountPortUniqueDown(ctx context.Context, db *bun.DB) error {
	var n int
	if err := db.NewRaw("SELECT COUNT(*) FROM (SELECT username, host FROM accounts GROUP BY username, host HAVING COUNT(*) > 1) d").Scan(ctx, &n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%d user and host pairs have accounts on several ports; delete all but one of each first", n)
	}
	return setAccountUnique(ctx, db, []string{"username", "host"})
}

// setAccountUnique replaces the unique key of accounts besides the primary
// key with one on columns. Its name depends on how the database was created,
// so it is looked up.
func setAccountUnique(ctx context.Context, db *bun.DB, columns []string) error {
	name := "accounts_" + strings.Join(columns, "_")
	list := strings.Join(columns, ", ")
	switch db.Dialect().Name() {
	case dialect.SQLite:
		return rebuildSQLiteAccounts(ctx, db, list)
	case dialect.PG:
		return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
			var old []string
			if err := tx.NewRaw("SELECT conname FROM pg_constraint WHERE conrelid = 'accounts'::regclass AND contype = 'u'").Scan(ctx, &old); err != nil {
				return err
			}
			for _, constraint := range old {
				if _, err := tx.ExecContext(ctx, "ALTER TABLE accounts DROP CONSTRAINT ?", bun.Ident(constraint)); err != nil {
					return err
				}
			}
			_, err := tx.ExecContext(ctx, "ALTER TABLE accounts ADD CONSTRAINT ? UNIQUE ("+list+")", bun.Ident(name))
			return err
		})
	case dialect.MySQL:
		var old []string
		if err := db.NewRaw("SELECT DISTINCT index_name FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'accounts' AND non_unique = 0 AND index_name <> 'PRIMARY'").Scan(ctx, &old); err != nil {
			return err
		}
		// one statement, as MySQL commits each DDL statement on its own
		statement := "ALTER TABLE accounts"
		for _, index := range old {
			statement += " DROP INDEX `" + strings.ReplaceAll(index, "`", "``") + "`,"
		}
		_, err := db.ExecContext(ctx, statement+" ADD UNIQUE INDEX ? ("+list+")", bun.Ident(name))
		return err
	default:
		return fmt.Errorf("unsupported database dialect: %s", db.Dialect().Name())
	}
}

// rebuildSQLiteAccounts recreates accounts with a unique key on columns, as
// SQLite cannot drop a table constraint. Migrations run without foreign key
// checks, so the tags and rules naming accounts stay; ids and the sequence
// are kept.
func rebuildSQLiteAccounts(ctx context.Context, db *bun.DB, columns string) error {
	const all = `"id", "username", "host", "port", "serial", "is_active", "is_dirty", "connector", "connector_secret", "connector_secret_rollback", "connector_cache", "description", "contact_failures", "last_contact_at", "last_failure_at", "last_failure_category"`
	quoted := `"` + strings.ReplaceAll(columns, ", ", `", "`) + `"`
	statements := []string{
		`CREATE TEMP TABLE keymaster_account_sequence AS SELECT seq FROM sqlite_sequence WHERE name = 'accounts'`,
		`CREATE TABLE "accounts_new" ("id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT, "username" VARCHAR NOT NULL, "host" VARCHAR NOT NULL DEFAULT '', "port" INTEGER NOT NULL DEFAULT 22, "serial" INTEGER NOT NULL DEFAULT 0, "is_active" BOOLEAN NOT NULL DEFAULT true, "is_dirty" BOOLEAN NOT NULL DEFAULT true, "connector" VARCHAR NOT NULL DEFAULT '', "connector_secret" text NOT NULL DEFAULT (''), "connector_secret_rollback" text, "connector_cache" text NOT NULL DEFAULT (''), "description" TEXT NOT NULL DEFAULT '', "contact_failures" INTEGER NOT NULL DEFAULT 0, "last_contact_at" TIMESTAMP NULL, "last_failure_at" TIMESTAMP NULL, "last_failure_category" VARCHAR(64) NOT NULL DEFAULT '', CONSTRAINT "accounts_` + strings.ReplaceAll(columns, ", ", "_") + `" UNIQUE (` + quoted + `))`,
		`INSERT INTO "accounts_new" (` + all + `) SELECT ` + all + ` FROM "accounts"`,
		`DROP TABLE "accounts"`,
		`ALTER TABLE "accounts_new" RENAME TO "accounts"`,
		`INSERT INTO sqlite_sequence (name, seq) SELECT 'accounts', seq FROM keymaster_account_sequence WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'accounts')`,
		`UPDATE sqlite_sequence SET seq = MAX(seq, COALESCE((SELECT seq FROM keymaster_account_sequence), 0)) WHERE name = 'accounts'`,
		`DROP TABLE keymaster_account_sequence`,
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var fk int
		if err := tx.NewRaw("PRAGMA foreign_keys").Scan(ctx, &fk); err != nil {
			return err
		}
		if fk != 0 {
			// dropping accounts would cascade into its tags and rules
			return fmt.Errorf("rebuilding accounts needs foreign keys off")
		}
		for _, statement := range statements {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
}
