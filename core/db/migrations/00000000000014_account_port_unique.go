// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// portUniqueAccount is the accounts table as of this migration, without its
// unique key, which is an index of its own.
type portUniqueAccount struct {
	bun.BaseModel `bun:"table:accounts"`

	ID                      int            `bun:"id,pk,autoincrement"`
	Username                string         `bun:"username,notnull"`
	Host                    string         `bun:"host,notnull,default:''"`
	Port                    int            `bun:"port,notnull,default:22"`
	Serial                  int            `bun:"serial,notnull,default:0"`
	IsActive                bool           `bun:"is_active,notnull,default:true"`
	IsDirty                 bool           `bun:"is_dirty,notnull,default:true"`
	Connector               string         `bun:"connector,notnull,default:''"`
	ConnectorSecret         string         `bun:"connector_secret,type:text,notnull,default:('')"`
	ConnectorSecretRollback sql.NullString `bun:"connector_secret_rollback,type:text"`
	ConnectorCache          string         `bun:"connector_cache,type:text,notnull,default:('')"`
	Description             string         `bun:"description,type:text,notnull,default:''"`
	ContactFailures         int            `bun:"contact_failures,notnull,default:0"`
	LastContactAt           *time.Time     `bun:"last_contact_at,type:timestamp,nullzero"`
	LastFailureAt           *time.Time     `bun:"last_failure_at,type:timestamp,nullzero"`
	LastFailureCategory     string         `bun:"last_failure_category,type:varchar(64),notnull,default:''"`
}

const (
	accountUniqueOld = "accounts_username_host"
	accountUniqueNew = "accounts_username_host_port"
)

func init() {
	Migrations.MustRegister(accountPortUniqueUp, accountPortUniqueDown)
}

// accountPortUniqueUp makes accounts unique by user, host and port, so one
// host can carry the same user on two SSH servers (e.g. Gitea's own sshd).
// The old key's name depends on how the database was created, so it is
// looked up. Port 0, which connected on 22, becomes 22.
func accountPortUniqueUp(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// writes first (see tagsAndRulesUp); the old key allows one port per
		// user and host, so this collides with nothing
		if _, err := tx.NewUpdate().Model((*portUniqueAccount)(nil)).Set("port = ?", 22).Where("port <= ?", 0).Exec(ctx); err != nil {
			return err
		}
		switch tx.Dialect().Name() {
		case dialect.SQLite:
			// SQLite cannot drop a table constraint
			if err := rebuildSQLiteAccounts(ctx, tx); err != nil {
				return err
			}
		case dialect.PG:
			var old []string
			if err := tx.NewSelect().Table("pg_constraint").Column("conname").
				Where("conrelid = ?::regclass", "accounts").Where("contype = ?", "u").Scan(ctx, &old); err != nil {
				return err
			}
			for _, name := range old {
				if _, err := tx.ExecContext(ctx, "ALTER TABLE ? DROP CONSTRAINT ?", bun.Ident("accounts"), bun.Ident(name)); err != nil {
					return err
				}
			}
		case dialect.MySQL:
			// DDL commits at once; a failed run leaves the new index missing,
			// which the next one adds
			var old []string
			if err := tx.NewSelect().TableExpr("information_schema.statistics").ColumnExpr("DISTINCT index_name").
				Where("table_schema = DATABASE()").Where("table_name = ?", "accounts").
				Where("non_unique = ?", 0).Where("index_name <> ?", "PRIMARY").Scan(ctx, &old); err != nil {
				return err
			}
			for _, name := range old {
				if _, err := tx.ExecContext(ctx, "DROP INDEX ? ON ?", bun.Ident(name), bun.Ident("accounts")); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unsupported database dialect: %s", tx.Dialect().Name())
		}
		_, err := tx.NewCreateIndex().Model((*portUniqueAccount)(nil)).Unique().Index(accountUniqueNew).
			Column("username", "host", "port").Exec(ctx)
		return err
	})
}

// accountPortUniqueDown goes back to user and host. It fails while two
// accounts differ only by port.
func accountPortUniqueDown(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		n, err := tx.NewSelect().Model((*portUniqueAccount)(nil)).Column("username", "host").
			Group("username", "host").Having("COUNT(*) > 1").Count(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%d user and host pairs have accounts on several ports; delete all but one of each first", n)
		}
		if tx.Dialect().Name() == dialect.MySQL {
			_, err = tx.ExecContext(ctx, "DROP INDEX ? ON ?", bun.Ident(accountUniqueNew), bun.Ident("accounts"))
		} else {
			_, err = tx.NewDropIndex().Index(accountUniqueNew).Exec(ctx)
		}
		if err != nil {
			return err
		}
		if tx.Dialect().Name() == dialect.PG {
			// a constraint, as before, so the migration finds it again
			_, err = tx.ExecContext(ctx, "ALTER TABLE ? ADD CONSTRAINT ? UNIQUE (?, ?)",
				bun.Ident("accounts"), bun.Ident(accountUniqueOld), bun.Ident("username"), bun.Ident("host"))
			return err
		}
		_, err = tx.NewCreateIndex().Model((*portUniqueAccount)(nil)).Unique().Index(accountUniqueOld).
			Column("username", "host").Exec(ctx)
		return err
	})
}

// rebuildSQLiteAccounts recreates accounts without its table constraint.
// Migrations run without foreign key checks, so the tags and rules naming
// accounts stay; ids and the sequence are kept.
func rebuildSQLiteAccounts(ctx context.Context, tx bun.Tx) error {
	var fk int
	if err := tx.NewRaw("PRAGMA foreign_keys").Scan(ctx, &fk); err != nil {
		return err
	}
	if fk != 0 {
		// dropping accounts would cascade into its tags and rules
		return fmt.Errorf("rebuilding accounts needs foreign keys off")
	}
	var seq []int
	if err := tx.NewSelect().Table("sqlite_sequence").Column("seq").Where("name = ?", "accounts").Scan(ctx, &seq); err != nil {
		return err
	}
	if _, err := tx.NewCreateTable().Model((*portUniqueAccount)(nil)).ModelTableExpr("?", bun.Ident("accounts_new")).Exec(ctx); err != nil {
		return err
	}
	rows := tx.NewSelect().Model((*portUniqueAccount)(nil)).ModelTableExpr("? AS ?", bun.Ident("accounts"), bun.Ident("port_unique_account"))
	if _, err := tx.ExecContext(ctx, "INSERT INTO ? ?", bun.Ident("accounts_new"), rows); err != nil {
		return err
	}
	if _, err := tx.NewDropTable().Table("accounts").Exec(ctx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "ALTER TABLE ? RENAME TO ?", bun.Ident("accounts_new"), bun.Ident("accounts")); err != nil {
		return err
	}
	if len(seq) == 0 {
		return nil
	}
	// the copy set the sequence to the highest id, or none for no rows;
	// deleted ids above it stay used
	res, err := tx.NewUpdate().Table("sqlite_sequence").Set("seq = MAX(seq, ?)", seq[0]).Where("name = ?", "accounts").Exec(ctx)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err = tx.NewInsert().Model(&map[string]any{"name": "accounts", "seq": seq[0]}).TableExpr("sqlite_sequence").Exec(ctx)
	return err
}
