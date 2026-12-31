// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// The tables for the server that other devices reach, as of this migration.

type remoteDevice struct {
	bun.BaseModel `bun:"table:devices"`

	ID            int    `bun:"id,pk,autoincrement"`
	Name          string `bun:"name,type:varchar(64),notnull"`
	PublicKey     string `bun:"public_key,type:text,notnull"`
	IsActive      bool   `bun:"is_active,notnull,default:true"`
	FailedUnlocks int    `bun:"failed_unlocks,notnull,default:0"`
	CreatedAt     int64  `bun:"created_at,notnull"`
	LastSeenAt    int64  `bun:"last_seen_at,notnull,default:0"`
	LastAddress   string `bun:"last_address,type:varchar(64),notnull,default:''"`
}

type remoteSetting struct {
	bun.BaseModel `bun:"table:server_settings"`

	Name  string `bun:"name,pk,type:varchar(64)"`
	Value string `bun:"value,type:text,notnull"`
}

type remoteAuditChange struct {
	bun.BaseModel `bun:"table:audit_changes"`

	ID        int            `bun:"id,pk,autoincrement"`
	AuditID   int            `bun:"audit_id,notnull"`
	CreatedAt int64          `bun:"created_at,notnull"`
	Kind      string         `bun:"kind,type:varchar(32),notnull"`
	Record    string         `bun:"record,type:varchar(191),notnull"`
	OnHost    bool           `bun:"on_host,notnull,default:false"`
	OldValues sql.NullString `bun:"old_values,type:text"`
	NewValues sql.NullString `bun:"new_values,type:text"`
}

func init() {
	Migrations.MustRegister(remoteServerUp, remoteServerDown)
}

// remoteServerUp adds the paired devices, what the server keeps for itself
// (its identity and the password) and what each audit entry changed.
func remoteServerUp(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, model := range []any{(*remoteDevice)(nil), (*remoteSetting)(nil), (*remoteAuditChange)(nil)} {
			if _, err := tx.NewCreateTable().Model(model).Exec(ctx); err != nil {
				return err
			}
		}
		for _, column := range []string{"audit_id", "created_at"} {
			if _, err := tx.NewCreateIndex().Model((*remoteAuditChange)(nil)).Index("idx_audit_changes_" + column).Column(column).Exec(ctx); err != nil {
				return err
			}
		}
		if _, err := tx.NewAddColumn().Table("audit_log").ColumnExpr("? BIGINT NULL", bun.Ident("device_id")).Exec(ctx); err != nil {
			return err
		}
		switch tx.Dialect().Name() {
		case dialect.SQLite, dialect.PG:
			return nil
		case dialect.MySQL:
			// a deleted account holds its secret and its cache, each a text
			for _, column := range []string{"old_values", "new_values"} {
				if _, err := tx.ExecContext(ctx, "ALTER TABLE ? MODIFY ? MEDIUMTEXT", bun.Ident("audit_changes"), bun.Ident(column)); err != nil {
					return err
				}
			}
			return nil
		default:
			return fmt.Errorf("unsupported database dialect: %s", tx.Dialect().Name())
		}
	})
}

func remoteServerDown(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewDropColumn().Table("audit_log").Column("device_id").Exec(ctx); err != nil {
			return err
		}
		for _, model := range []any{(*remoteAuditChange)(nil), (*remoteSetting)(nil), (*remoteDevice)(nil)} {
			if _, err := tx.NewDropTable().Model(model).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}
