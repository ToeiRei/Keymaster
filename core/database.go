// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
)

// maintainedSetting is when the database was maintained last, in Unix seconds.
const maintainedSetting = "maintained_at"

// DatabaseInfo implements [api.Gate].
func (c *Core) DatabaseInfo(ctx context.Context) (api.DatabaseInfo, error) {
	info := api.DatabaseInfo{Type: c.config.Database.Type}
	if t, err := db.ParseTarget(c.config.Database.Type, c.config.Database.Dsn); err == nil {
		info.Place = t.Place
	}
	start := time.Now()
	stored, err := setting(ctx, c.bun, maintainedSetting)
	if err != nil {
		return info, err
	}
	info.Response = time.Since(start)
	if at, err := strconv.ParseInt(stored, 10, 64); err == nil {
		info.Maintained = time.Unix(at, 0)
	}
	if info.Size, err = db.Size(ctx, c.bun); err != nil {
		return info, err
	}
	err = c.bun.NewSelect().Table("bun_migrations").ColumnExpr("MAX(name)").Scan(ctx, &info.Migration)
	return info, err
}

// CheckDatabase connects to a database without changing it and tells where it
// is and whether [Core.CopyDatabase] would take it. Its errors keep the DSN's
// secrets.
func CheckDatabase(ctx context.Context, dbType, dsn string) (api.DatabaseCheck, error) {
	t, err := db.ParseTarget(dbType, dsn)
	if err != nil {
		return api.DatabaseCheck{}, err
	}
	unused, err := t.Unused(ctx)
	return api.DatabaseCheck{t.Place, unused}, err
}

// CopyDatabase copies everything into an unused database, all or nothing:
// unlike a backup also devices, the server's identity and password, and what
// a rollback needs. The caller keeps others from changing anything meanwhile.
// It audits server.move there. Its errors keep the DSN's secrets.
func (c *Core) CopyDatabase(ctx context.Context, dbType, dsn string) error {
	check, err := CheckDatabase(ctx, dbType, dsn)
	if err != nil {
		return err
	}
	if !check.Unused {
		return i18n.NewError("errors.client.database_not_empty")
	}
	t, err := db.ParseTarget(dbType, dsn)
	if err != nil {
		return err
	}
	cfg := c.config
	cfg.Database = config.ConfigDatabase{Type: dbType, Dsn: dsn}
	to, err := Open(cfg, c.referer)
	if err != nil {
		return t.Safe(err)
	}
	err = c.readInTx(ctx, func(txCtx context.Context, from *Core) error {
		return to.runInTx(txCtx, func(txCtx context.Context, tx bun.Tx) error {
			if err := db.CopyAll(txCtx, ctx, from.bun, tx); err != nil {
				return err
			}
			return to.writeAuditLog(txCtx, tx, "server.move", api.AuditLogDetails{{Key: "from", Value: c.config.Database.Type}, {Key: "to", Value: dbType}})
		})
	})
	if closeErr := to.Close(context.WithoutCancel(ctx)); err == nil {
		err = closeErr
	}
	return t.Safe(err)
}
