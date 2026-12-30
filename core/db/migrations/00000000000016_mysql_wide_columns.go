// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

func init() {
	Migrations.MustRegister(mysqlColumnsUp, mysqlColumnsDown)
}

// mysqlColumnsUp makes MySQL take what SQLite and PostgreSQL do: users and
// hosts that differ only by case or accents, and long texts.
func mysqlColumnsUp(ctx context.Context, db *bun.DB) error {
	return modifyMySQL(ctx, db,
		[3]string{"accounts", "username", "VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL"},
		[3]string{"accounts", "host", "VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL"},
		[3]string{"public_keys", "comment", "TEXT NOT NULL"},
		[3]string{"audit_log", "details", "MEDIUMTEXT"},
	)
}

// mysqlColumnsDown fails while a value does not fit.
func mysqlColumnsDown(ctx context.Context, db *bun.DB) error {
	return modifyMySQL(ctx, db,
		[3]string{"accounts", "username", "VARCHAR(255) NOT NULL"},
		[3]string{"accounts", "host", "VARCHAR(255) NOT NULL"},
		[3]string{"public_keys", "comment", "VARCHAR(255) NOT NULL"},
		[3]string{"audit_log", "details", "TEXT"},
	)
}

// modifyMySQL changes columns: table, name and definition.
func modifyMySQL(ctx context.Context, db *bun.DB, columns ...[3]string) error {
	if db.Dialect().Name() != dialect.MySQL {
		return nil
	}
	for _, c := range columns {
		if _, err := db.ExecContext(ctx, "ALTER TABLE ? MODIFY ? ?", bun.Ident(c[0]), bun.Ident(c[1]), bun.Safe(c[2])); err != nil {
			return err
		}
	}
	return nil
}
