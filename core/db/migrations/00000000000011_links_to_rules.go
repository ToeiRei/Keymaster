// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"database/sql"

	"github.com/uptrace/bun"
)

// linksLink is the links table as of this migration, for the rollback.
type linksLink struct {
	bun.BaseModel `bun:"table:links"`

	AccountID   int          `bun:"account_id,pk"`
	PublicKeyID int          `bun:"public_key_id,pk"`
	ExpiresAt   sql.NullTime `bun:"expires_at"`
}

func init() {
	Migrations.MustRegister(linksToRulesUp, linksToRulesDown)
}

// linksToRulesUp turns every link into a rule giving its key to its account
// with the same expiry, and drops the links. No rule names one key and one
// account yet (they were links), so none can clash. One statement, so the
// transaction writes first (see tagsAndRulesUp).
func linksToRulesUp(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		links := tx.NewSelect().Table("links").
			Column("public_key_id").ColumnExpr("?", "").Column("account_id").ColumnExpr("?", "").Column("expires_at").
			Order("account_id", "public_key_id")
		if _, err := tx.ExecContext(ctx, "INSERT INTO rules (public_key_id, public_key_tag, account_id, account_tag, expires_at) ?", links); err != nil {
			return err
		}
		_, err := tx.NewDropTable().Model((*linksLink)(nil)).IfExists().Exec(ctx)
		return err
	})
}

// linksToRulesDown turns the rules for one key and one account back into
// links and deletes the rules for all keys, which the code before could not
// read.
func linksToRulesDown(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewCreateTable().Model((*linksLink)(nil)).
			ForeignKey(`(account_id) REFERENCES accounts (id) ON DELETE CASCADE`).
			ForeignKey(`(public_key_id) REFERENCES public_keys (id) ON DELETE CASCADE`).
			IfNotExists().Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*tagsRule)(nil)).Where("public_key_id IS NULL").Where("public_key_tag = ''").Exec(ctx); err != nil {
			return err
		}
		var rules []tagsRule
		if err := tx.NewSelect().Model(&rules).Where("public_key_id IS NOT NULL").Where("account_id IS NOT NULL").
			Order("id").Scan(ctx); err != nil {
			return err
		}
		for _, r := range rules {
			link := linksLink{AccountID: int(r.AccountID.Int64), PublicKeyID: int(r.PublicKeyID.Int64), ExpiresAt: r.ExpiresAt}
			if _, err := tx.NewInsert().Model(&link).Exec(ctx); err != nil {
				return err
			}
			if _, err := tx.NewDelete().Model((*tagsRule)(nil)).Where("id = ?", r.ID).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}
