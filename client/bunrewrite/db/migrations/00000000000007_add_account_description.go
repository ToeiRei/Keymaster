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
// can be recognised by what it is rather than by its address.
func addAccountDescriptionUp(ctx context.Context, db *bun.DB) error {
	_, err := db.ExecContext(ctx, "ALTER TABLE accounts ADD COLUMN description TEXT NOT NULL DEFAULT ''")
	return err
}

func addAccountDescriptionDown(ctx context.Context, db *bun.DB) error {
	_, err := db.ExecContext(ctx, "ALTER TABLE accounts DROP COLUMN ?", bun.Ident("description"))
	return err
}
