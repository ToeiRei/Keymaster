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
	"net/url"
	"slices"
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

	// SQLite checks foreign keys only where a connection enables them, and
	// the legacy migrations rebuild parent tables, which a check would
	// cascade into. Migrations get connections without it, the client with.
	memory := driver == "sqlite" && strings.Contains(dsn, ":memory:")
	clientDSN, migrationDSN := dsn, dsn
	if driver == "sqlite" && !memory {
		if clientDSN, err = withForeignKeys(dsn, true); err == nil {
			migrationDSN, err = withForeignKeys(dsn, false)
		}
		if err != nil {
			slog.Info("database initialization failed", "backend", driver, "stage", "open")
			return nil, nil, nil, fmt.Errorf("failed to open database: %w", err)
		}
	}

	conn, err := sql.Open(driver, clientDSN)
	if err != nil {
		slog.Info("database initialization failed", "backend", driver, "stage", "open")
		return nil, nil, nil, fmt.Errorf("failed to open database: %w", err)
	}

	// SQLite in-memory databases live per-connection; pin the pool to a single
	// connection so the schema created by migrations is visible to every query.
	if memory {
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

	if err := migrateSchema(ctx, driver, migrationDSN, clientDSN, conn, bunDB, hook, dbType); err != nil {
		slog.Info("database initialization failed", "backend", driver, "stage", "migrations")
		return nil, nil, nil, fmt.Errorf("failed to run migrations: %w", errors.Join(err, closeDB(ctx)))
	}
	if memory {
		// the pool's only connection, which the migrations ran on
		if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
			slog.Info("database initialization failed", "backend", driver, "stage", "migrations")
			return nil, nil, nil, errors.Join(err, closeDB(ctx))
		}
	}

	slog.Info("database initialized", "backend", driver)
	return bunDB, hook.lock, closeDB, nil
}

// migrateSchema runs the migrations on conn, or, where the client's connections
// differ from the migrations', on connections of their own, which
// hold to the lock of bunDB.
func migrateSchema(ctx context.Context, driver, migrationDSN, clientDSN string, conn *sql.DB, bunDB *bun.DB, hook lockHook, dbType string) error {
	if migrationDSN == clientDSN {
		return runMigrations(ctx, conn, bunDB, dbType)
	}
	migrationConn, err := sql.Open(driver, migrationDSN)
	if err != nil {
		return err
	}
	migrationDB := bun.NewDB(migrationConn, bunDB.Dialect()).WithQueryHook(hook)
	return errors.Join(runMigrations(ctx, migrationConn, migrationDB, dbType), migrationConn.Close())
}

// withForeignKeys sets foreign_keys in a SQLite DSN, replacing any setting
// of its own: the modernc.org/sqlite driver applies _foreign_keys after every
// _pragma, and of those not the last but the one sorting last.
func withForeignKeys(dsn string, on bool) (string, error) {
	path, query, _ := strings.Cut(dsn, "?")
	q, err := url.ParseQuery(query)
	if err != nil {
		return "", err
	}
	q.Del("_fk")
	pragmas := slices.DeleteFunc(q["_pragma"], func(pragma string) bool {
		name, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(pragma)), "(")
		name, _, _ = strings.Cut(name, "=")
		return strings.TrimSpace(name) == "foreign_keys"
	})
	if len(pragmas) > 0 {
		q["_pragma"] = pragmas
	} else {
		q.Del("_pragma")
	}
	q.Set("_foreign_keys", "0")
	if on {
		q.Set("_foreign_keys", "1")
	}
	return path + "?" + q.Encode(), nil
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
