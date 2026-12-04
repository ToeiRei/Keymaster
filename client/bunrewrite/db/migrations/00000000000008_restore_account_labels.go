// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"

	"github.com/uptrace/bun"
)

func init() {
	Migrations.MustRegister(restoreAccountLabelsUp, restoreAccountLabelsDown)
}

// restoreAccountLabelsUp moves captured legacy labels to empty descriptions.
func restoreAccountLabelsUp(ctx context.Context, db *bun.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS keymaster_legacy_account_labels (account_id INTEGER PRIMARY KEY, label TEXT NOT NULL)`); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE accounts SET description = (
			SELECT label FROM keymaster_legacy_account_labels WHERE account_id = accounts.id
		)
		WHERE description = ''
		  AND EXISTS (SELECT 1 FROM keymaster_legacy_account_labels WHERE account_id = accounts.id)
	`); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DROP TABLE keymaster_legacy_account_labels`)
	return err
}

// restoreAccountLabelsDown retains descriptions when rolling back.
func restoreAccountLabelsDown(_ context.Context, _ *bun.DB) error {
	return nil
}
