// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"

	"github.com/uptrace/bun"
)

func init() {
	Migrations.MustRegister(addAccountDescriptionUp, addAccountDescriptionDown)
}

// addAccountDescriptionUp adds a free-text description to accounts, so a host
// can be recognised by what it is rather than by its address. VARCHAR rather
// than TEXT: MySQL refuses a literal default on TEXT columns.
func addAccountDescriptionUp(ctx context.Context, db *bun.DB) error {
	_, err := db.NewAddColumn().Table("accounts").
		ColumnExpr("? VARCHAR(255) NOT NULL DEFAULT ''", bun.Ident("description")).
		Exec(ctx)
	return err
}

func addAccountDescriptionDown(ctx context.Context, db *bun.DB) error {
	_, err := db.NewDropColumn().Table("accounts").Column("description").Exec(ctx)
	return err
}
