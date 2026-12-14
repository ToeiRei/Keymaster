// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/mysqldialect"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/schema"

	// sql drivers
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// Open resolves the SQL driver for dbType, opens a connection to dsn, takes
// the database lock, applies the embedded schema migrations, and returns a bun
// database with the client's models registered, the lock's context and a
// function that releases the lock and closes the database. Once the lock is
// lost, every query through the database fails with [ErrLockLost] and the
// lock's context is cancelled with it.
func Open(ctx context.Context, dbType, dsn string) (*bun.DB, context.Context, func(context.Context) error, error) {
	// A failure is logged at info level only, adding the stage: the error is
	// returned, and whoever handles it reports it.
	driver, dialect, err := resolveDriver(dbType)
	if err != nil {
		slog.Info("database initialization failed", "stage", "driver")
		return nil, nil, nil, err
	}
	slog.Info("database initialization started", "backend", driver)

	if driver == "sqlite" {
		dsn = sqliteDSN(dsn)
	}

	conn, err := sql.Open(driver, dsn)
	if err != nil {
		slog.Info("database initialization failed", "backend", driver, "stage", "open")
		return nil, nil, nil, fmt.Errorf("failed to open database: %w", err)
	}

	// SQLite in-memory databases live per-connection; pin the pool to a single
	// connection so the schema created by migrations is visible to every query.
	if driver == "sqlite" && strings.Contains(dsn, ":memory:") {
		conn.SetMaxOpenConns(1)
		conn.SetMaxIdleConns(1)
	}

	bunDB := bun.NewDB(conn, dialect)
	hook, release, err := acquireLock(ctx, bunDB)
	if err != nil {
		slog.Info("database initialization failed", "backend", driver, "stage", "lock")
		return nil, nil, nil, errors.Join(err, bunDB.Close())
	}
	closeDB := func(ctx context.Context) error {
		return errors.Join(release(ctx), bunDB.Close())
	}
	// the lock's own statements stay on the unhooked bunDB; the migrations run
	// through the hook, except the frozen legacy runner on conn
	bunDB = bunDB.WithQueryHook(hook)

	bunDB.RegisterModel((*PublicKeyTagModel)(nil), (*AccountTagModel)(nil), (*RuleModel)(nil), (*TagModel)(nil))

	if err := runMigrations(ctx, conn, bunDB, dbType); err != nil {
		slog.Info("database initialization failed", "backend", driver, "stage", "migrations")
		return nil, nil, nil, fmt.Errorf("failed to run migrations: %w", errors.Join(err, closeDB(ctx)))
	}

	slog.Info("database initialized", "backend", driver)
	return bunDB, hook.lock, closeDB, nil
}

// sqliteDSN adds what a file database needs to dsn, unless dsn sets it.
// In-memory databases don't benefit and are pinned to one connection below.
func sqliteDSN(dsn string) string {
	if strings.Contains(dsn, ":memory:") {
		return dsn
	}
	var params []string
	if !strings.Contains(dsn, "_pragma=busy_timeout") {
		// Without a busy_timeout, a writer that finds the database locked by
		// another connection fails immediately with "database is locked"
		// instead of waiting, exactly what happens when deploy/verify run
		// several accounts concurrently (see runAccounts). WAL mode also lets
		// readers proceed without blocking on a writer. Both are applied by
		// the modernc.org/sqlite driver per-connection via _pragma params.
		params = append(params, "_pragma=busy_timeout(5000)", "_pragma=journal_mode(WAL)")
	}
	if !strings.Contains(dsn, "_txlock=") {
		// a deferred transaction that reads first fails at once when another
		// connection commits before its first write; an immediate one takes
		// the write lock up front and waits under busy_timeout
		params = append(params, "_txlock=immediate")
	}
	if len(params) == 0 {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + strings.Join(params, "&")
}

// resolveDriver maps a configured database type to its database/sql driver name
// and matching bun dialect.
func resolveDriver(dbType string) (driver string, dialect schema.Dialect, err error) {
	switch dbType {
	case "sqlite":
		return "sqlite", sqlitedialect.New(), nil
	case "postgres":
		return "pgx", pgdialect.New(), nil
	case "mysql":
		// the dialect writes the wall clock without a zone; keep it UTC, as
		// the driver reads it back as UTC
		return "mysql", mysqldialect.New(mysqldialect.WithTimeLocation("UTC")), nil
	default:
		return "", nil, fmt.Errorf("unknown db type: %s", dbType)
	}
}
