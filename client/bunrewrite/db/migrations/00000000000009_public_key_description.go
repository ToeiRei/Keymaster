// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

func init() {
	Migrations.MustRegister(publicKeyDescriptionUp, publicKeyDescriptionDown)
}

func publicKeyDescriptionUp(ctx context.Context, db *bun.DB) error {
	switch db.Dialect().Name() {
	case dialect.SQLite:
		return rebuildSQLitePublicKeys(ctx, db, false)
	case dialect.PG:
		_, err := db.ExecContext(ctx, `ALTER TABLE public_keys DROP CONSTRAINT public_keys_comment_key, ADD COLUMN description TEXT NOT NULL DEFAULT ''`)
		return err
	case dialect.MySQL:
		_, err := db.ExecContext(ctx, "ALTER TABLE public_keys DROP INDEX `comment`, ADD COLUMN description TEXT NOT NULL DEFAULT ('')")
		return err
	default:
		return fmt.Errorf("unsupported database dialect: %s", db.Dialect().Name())
	}
}

func publicKeyDescriptionDown(ctx context.Context, db *bun.DB) error {
	switch db.Dialect().Name() {
	case dialect.SQLite:
		return rebuildSQLitePublicKeys(ctx, db, true)
	case dialect.PG:
		_, err := db.ExecContext(ctx, `ALTER TABLE public_keys ADD CONSTRAINT public_keys_comment_key UNIQUE (comment), DROP COLUMN description`)
		return err
	case dialect.MySQL:
		_, err := db.ExecContext(ctx, "ALTER TABLE public_keys ADD UNIQUE INDEX `comment` (`comment`), DROP COLUMN description")
		return err
	default:
		return fmt.Errorf("unsupported database dialect: %s", db.Dialect().Name())
	}
}

// SQLite cannot drop a column's UNIQUE constraint. Rebuild the parent and its
// links in one transaction so foreign-key cascades cannot erase assignments.
func rebuildSQLitePublicKeys(ctx context.Context, db *bun.DB, down bool) error {
	unique, description, columns := "", ", description TEXT NOT NULL DEFAULT ''", ", description"
	if down {
		unique, description, columns = " UNIQUE", "", ""
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		statements := []string{
			`CREATE TABLE public_keys_new (id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT, algorithm TEXT NOT NULL, data TEXT NOT NULL, comment TEXT NOT NULL` + unique + `, is_global BOOLEAN NOT NULL DEFAULT false, expires_at TIMESTAMP` + description + `)`,
			`INSERT INTO public_keys_new (id, algorithm, data, comment, is_global, expires_at` + columns + `) SELECT id, algorithm, data, comment, is_global, expires_at` + columns + ` FROM public_keys`,
			`CREATE TEMP TABLE keymaster_key_sequence AS SELECT seq FROM sqlite_sequence WHERE name = 'public_keys'`,
			`CREATE TEMP TABLE keymaster_links_backup AS SELECT account_id, public_key_id, expires_at FROM links`,
			`DROP TABLE links`,
			`DROP TABLE public_keys`,
			`ALTER TABLE public_keys_new RENAME TO public_keys`,
			`INSERT INTO sqlite_sequence (name, seq) SELECT 'public_keys', seq FROM keymaster_key_sequence WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'public_keys')`,
			`UPDATE sqlite_sequence SET seq = MAX(seq, COALESCE((SELECT seq FROM keymaster_key_sequence), 0)) WHERE name = 'public_keys'`,
			`DROP TABLE keymaster_key_sequence`,
			`CREATE TABLE links (account_id INTEGER NOT NULL, public_key_id INTEGER NOT NULL, expires_at TIMESTAMP, PRIMARY KEY (account_id, public_key_id), FOREIGN KEY (account_id) REFERENCES accounts (id) ON DELETE CASCADE, FOREIGN KEY (public_key_id) REFERENCES public_keys (id) ON DELETE CASCADE)`,
			`INSERT INTO links (account_id, public_key_id, expires_at) SELECT account_id, public_key_id, expires_at FROM keymaster_links_backup`,
			`DROP TABLE keymaster_links_backup`,
		}
		// The old schema has no description when upgrading.
		if !down {
			statements[1] = `INSERT INTO public_keys_new (id, algorithm, data, comment, is_global, expires_at) SELECT id, algorithm, data, comment, is_global, expires_at FROM public_keys`
		}
		for _, statement := range statements {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
}
