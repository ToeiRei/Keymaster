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
	Migrations.MustRegister(addAccountDescriptionUp, addAccountDescriptionDown)
}

// addAccountDescriptionUp adds a free-text description to accounts, so a host
// can be recognised by what it is rather than by its address. TEXT, because
// legacy labels moved here by 00000000000008 have no length limit. MySQL only
// accepts an expression default on TEXT, which SQLite refuses in ADD COLUMN.
func addAccountDescriptionUp(ctx context.Context, db *bun.DB) error {
	definition := "? TEXT NOT NULL DEFAULT ''"
	if db.Dialect().Name() == dialect.MySQL {
		definition = "? TEXT NOT NULL DEFAULT ('')"
	}
	_, err := db.NewAddColumn().Table("accounts").
		ColumnExpr(definition, bun.Ident("description")).
		Exec(ctx)
	return err
}

func addAccountDescriptionDown(ctx context.Context, db *bun.DB) error {
	_, err := db.NewDropColumn().Table("accounts").Column("description").Exec(ctx)
	return err
}
