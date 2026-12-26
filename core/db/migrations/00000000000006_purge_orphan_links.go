// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"

	"github.com/uptrace/bun"
)

func init() {
	Migrations.MustRegister(purgeOrphanLinksUp, purgeOrphanLinksDown)
}

// purgeOrphanLinksUp deletes links whose account or public key no longer
// exists. The links table declares ON DELETE CASCADE, but SQLite ignores
// foreign keys unless enabled per connection, so deleting a key or account
// left its links behind.
func purgeOrphanLinksUp(ctx context.Context, db *bun.DB) error {
	for _, ref := range [][2]string{
		{"public_key_id", "public_keys"},
		{"account_id", "accounts"},
	} {
		column, table := ref[0], ref[1]
		if _, err := db.NewDelete().TableExpr("links").
			Where("? NOT IN (?)", bun.Ident(column), db.NewSelect().Table(table).Column("id")).
			Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

// purgeOrphanLinksDown is a no-op: the purged rows pointed at nothing.
func purgeOrphanLinksDown(_ context.Context, _ *bun.DB) error { return nil }
