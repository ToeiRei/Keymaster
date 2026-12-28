// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"

	"github.com/uptrace/bun"
)

// LegacyAccountLabel is a label saved from a legacy account before the legacy
// reshape drops the column. The bridge fills the table, this migration empties
// and drops it.
type LegacyAccountLabel struct {
	bun.BaseModel `bun:"table:keymaster_legacy_account_labels"`

	AccountID int    `bun:"account_id,pk"`
	Label     string `bun:"label,type:text,notnull"`
}

func init() {
	Migrations.MustRegister(restoreAccountLabelsUp, restoreAccountLabelsDown)
}

// restoreAccountLabelsUp moves captured legacy labels to empty descriptions.
func restoreAccountLabelsUp(ctx context.Context, db *bun.DB) error {
	if _, err := db.NewCreateTable().Model((*LegacyAccountLabel)(nil)).IfNotExists().Exec(ctx); err != nil {
		return err
	}

	var labels []LegacyAccountLabel
	if err := db.NewSelect().Model(&labels).Scan(ctx); err != nil {
		return err
	}
	for _, label := range labels {
		if _, err := db.NewUpdate().Table("accounts").
			Set("description = ?", label.Label).
			Where("id = ?", label.AccountID).
			Where("description = ?", "").
			Exec(ctx); err != nil {
			return err
		}
	}

	_, err := db.NewDropTable().Model((*LegacyAccountLabel)(nil)).IfExists().Exec(ctx)
	return err
}

// restoreAccountLabelsDown retains descriptions when rolling back.
func restoreAccountLabelsDown(_ context.Context, _ *bun.DB) error {
	return nil
}
