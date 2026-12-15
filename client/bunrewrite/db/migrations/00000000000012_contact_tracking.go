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
	Migrations.MustRegister(contactTrackingUp, contactTrackingDown)
}

// contactColumns are the columns contactTrackingUp adds to accounts.
var contactColumns = []string{"contact_failures", "last_contact_at", "last_failure_at", "last_failure_category"}

// contactTrackingUp records per account when its host was last reached and
// how often in a row that failed since.
func contactTrackingUp(ctx context.Context, db *bun.DB) error {
	timestamp := "TIMESTAMP"
	switch db.Dialect().Name() {
	case dialect.SQLite:
	case dialect.PG:
		timestamp = "TIMESTAMPTZ"
	case dialect.MySQL:
		timestamp = "DATETIME(6)"
	default:
		return fmt.Errorf("unsupported database dialect: %s", db.Dialect().Name())
	}
	definitions := []string{
		"? INTEGER NOT NULL DEFAULT 0",
		"? " + timestamp + " NULL",
		"? " + timestamp + " NULL",
		"? VARCHAR(64) NOT NULL DEFAULT ''",
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for i, column := range contactColumns {
			_, err := tx.NewAddColumn().Table("accounts").ColumnExpr(definitions[i], bun.Ident(column)).Exec(ctx)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func contactTrackingDown(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, column := range contactColumns {
			if _, err := tx.NewDropColumn().Table("accounts").Column(column).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}
