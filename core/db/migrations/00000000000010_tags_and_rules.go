// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"database/sql"

	"github.com/uptrace/bun"
)

// The tables for tags and rules, as of this migration. Tags are varchar so
// MySQL can index them. No foreign keys: the client deletes tag rows and rules
// with their key or account, as it does links.

type tagsPublicKeyTag struct {
	bun.BaseModel `bun:"table:public_key_tags"`

	PublicKeyID int    `bun:"public_key_id,pk"`
	Tag         string `bun:"tag,pk,type:varchar(64)"`
}

type tagsAccountTag struct {
	bun.BaseModel `bun:"table:account_tags"`

	AccountID int    `bun:"account_id,pk"`
	Tag       string `bun:"tag,pk,type:varchar(64)"`
}

type tagsRule struct {
	bun.BaseModel `bun:"table:rules"`

	ID           int           `bun:"id,pk,autoincrement"`
	PublicKeyID  sql.NullInt64 `bun:"public_key_id"`
	PublicKeyTag string        `bun:"public_key_tag,type:varchar(64),notnull,default:''"`
	AccountID    sql.NullInt64 `bun:"account_id"`
	AccountTag   string        `bun:"account_tag,type:varchar(64),notnull,default:''"`
	ExpiresAt    sql.NullTime  `bun:"expires_at"`
}

type tagsTag struct {
	bun.BaseModel `bun:"table:tags"`

	Name        string `bun:"name,pk,type:varchar(64)"`
	Color       string `bun:"color,type:varchar(16),notnull,default:''"`
	Description string `bun:"description,type:text,notnull,default:('')"`
}

func init() {
	Migrations.MustRegister(tagsAndRulesUp, tagsAndRulesDown)
}

// tagsAndRulesUp adds tags and rules and turns every global key into a rule
// giving it to all accounts, then drops the global flag. The rule never
// expires; the key's own expiry still applies, so deploys stay the same.
func tagsAndRulesUp(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// writes first: on SQLite a transaction that read first cannot wait
		// for the write lock, it fails if the lock's keep-alive wrote meanwhile
		for _, model := range []any{(*tagsPublicKeyTag)(nil), (*tagsAccountTag)(nil), (*tagsRule)(nil), (*tagsTag)(nil)} {
			if _, err := tx.NewCreateTable().Model(model).IfNotExists().Exec(ctx); err != nil {
				return err
			}
		}
		for _, index := range []struct {
			model any
			name  string
		}{
			{(*tagsPublicKeyTag)(nil), "idx_public_key_tags_tag"},
			{(*tagsAccountTag)(nil), "idx_account_tags_tag"},
		} {
			if _, err := tx.NewCreateIndex().Model(index.model).Index(index.name).IfNotExists().Column("tag").Exec(ctx); err != nil {
				return err
			}
		}

		var global []int
		if err := tx.NewSelect().Table("public_keys").Column("id").
			Where("is_global = ?", true).Order("id").Scan(ctx, &global); err != nil {
			return err
		}
		for _, id := range global {
			rule := tagsRule{PublicKeyID: sql.NullInt64{Int64: int64(id), Valid: true}}
			if _, err := tx.NewInsert().Model(&rule).Exec(ctx); err != nil {
				return err
			}
		}

		_, err := tx.NewDropColumn().Table("public_keys").Column("is_global").Exec(ctx)
		return err
	})
}

// tagsAndRulesDown restores the global flag of every key a never-expiring
// rule gives to all accounts and drops tags and rules; other rules are lost
// (a global flag cannot expire).
func tagsAndRulesDown(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewAddColumn().Table("public_keys").
			ColumnExpr("? BOOLEAN NOT NULL DEFAULT false", bun.Ident("is_global")).Exec(ctx); err != nil {
			return err
		}
		global := tx.NewSelect().Table("rules").Column("public_key_id").
			Where("public_key_id IS NOT NULL").Where("account_id IS NULL").Where("account_tag = ''").
			Where("expires_at IS NULL")
		if _, err := tx.NewUpdate().Table("public_keys").Set("is_global = ?", true).
			Where("id IN (?)", global).Exec(ctx); err != nil {
			return err
		}
		for _, model := range []any{(*tagsTag)(nil), (*tagsRule)(nil), (*tagsAccountTag)(nil), (*tagsPublicKeyTag)(nil)} {
			if _, err := tx.NewDropTable().Model(model).IfExists().Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}
