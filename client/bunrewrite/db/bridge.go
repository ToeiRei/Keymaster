// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/client/bunrewrite/db/legacymigrate"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db/migrations"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

// runMigrations brings conn/bunDB up to date using the Go-based migrator,
// bridging a pre-existing legacy (SQL-file) database into the new system
// exactly once.
func runMigrations(ctx context.Context, conn *sql.DB, bunDB *bun.DB, dbType string) (err error) {
	lock, err := NewOperationLock(ctx, bunDB)
	if err != nil {
		return err
	}
	release, err := lock.Acquire(ctx, true)
	if err != nil {
		return err
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		err = errors.Join(err, release(releaseCtx))
	}()

	migrator := migrate.NewMigrator(bunDB, migrations.Migrations, migrate.WithMarkAppliedOnSuccess(true))

	if err := migrator.Init(ctx); err != nil {
		return fmt.Errorf("initializing migrator: %w", err)
	}

	if err := CheckMigrationCompatibility(ctx, bunDB); err != nil {
		return err
	}

	if err := bridgeLegacySchema(ctx, conn, bunDB, migrator, dbType); err != nil {
		return fmt.Errorf("bridging legacy schema: %w", err)
	}

	if _, err := migrator.Migrate(ctx); err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}
	return nil
}

// CheckMigrationCompatibility rejects migrations unknown to this client.
func CheckMigrationCompatibility(ctx context.Context, bunDB *bun.DB) error {
	migrator := migrate.NewMigrator(bunDB, migrations.Migrations)
	missing, err := migrator.MissingMigrations(ctx)
	if err != nil {
		return fmt.Errorf("checking database migration compatibility: %w", err)
	}
	if len(missing) > 0 {
		names := make([]string, len(missing))
		for i, migration := range missing {
			names[i] = migration.Name
		}
		slices.Sort(names)
		return fmt.Errorf("database has migrations unknown to this Keymaster version: %v; upgrade Keymaster to a version compatible with the database", names)
	}

	return nil
}

// bridgeLegacySchema detects which of three starting states conn is in and
// does the minimally-correct thing:
//  1. Already on the new system (bun_migrations has entries) - nothing to do.
//  2. Legacy schema_migrations table exists (mid-chain 000001-000004, or
//     already fully at the old 000005 shape - both handled identically,
//     since the legacy runner is idempotent) - run the frozen legacy runner,
//     then mark ONLY the baseline migration applied without running its
//     Up(), since the schema it would create already exists. Any migration
//     registered after the baseline is left unapplied and runs for real.
//  3. Fresh database (neither table exists) - nothing to do; the baseline's
//     real Up() creates the schema from scratch via the query builder.
func bridgeLegacySchema(ctx context.Context, conn *sql.DB, bunDB *bun.DB, migrator *migrate.Migrator, dbType string) error {
	applied, err := migrator.AppliedMigrations(ctx)
	if err != nil {
		return err
	}
	if len(applied) > 0 {
		return nil
	}

	hasLegacyTable, err := tableExists(ctx, conn, dbType, "schema_migrations")
	if err != nil {
		return fmt.Errorf("checking for legacy schema_migrations table: %w", err)
	}
	if !hasLegacyTable {
		return nil
	}

	if err := captureLegacyAccountLabels(ctx, bunDB, dbType); err != nil {
		return fmt.Errorf("preserving legacy account labels: %w", err)
	}

	if err := legacymigrate.RunMigrations(conn, dbType); err != nil {
		return fmt.Errorf("running legacy migrations: %w", err)
	}

	return markBaselineApplied(ctx, migrator)
}

// captureLegacyAccountLabels persists labels before the legacy reshape drops
// them, so an interrupted bridge can resume without losing the values.
func captureLegacyAccountLabels(ctx context.Context, bunDB *bun.DB, dbType string) error {
	var query string
	switch dbType {
	case "sqlite":
		query = `SELECT 1 FROM pragma_table_info('accounts') WHERE name = ?`
	case "postgres":
		query = `SELECT 1 FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'accounts' AND column_name = $1`
	case "mysql":
		query = `SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'accounts' AND column_name = ?`
	default:
		return fmt.Errorf("unknown db type: %s", dbType)
	}
	var exists int
	if err := bunDB.DB.QueryRowContext(ctx, query, "label").Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("checking label column: %w", err)
	}

	if _, err := bunDB.NewCreateTable().Model((*migrations.LegacyAccountLabel)(nil)).IfNotExists().Exec(ctx); err != nil {
		return fmt.Errorf("creating label staging table: %w", err)
	}

	var saved []int
	if err := bunDB.NewSelect().Model((*migrations.LegacyAccountLabel)(nil)).Column("account_id").Scan(ctx, &saved); err != nil {
		return fmt.Errorf("reading saved account labels: %w", err)
	}
	var labels []migrations.LegacyAccountLabel
	if err := bunDB.NewSelect().Table("accounts").
		ColumnExpr("? AS ?", bun.Ident("id"), bun.Ident("account_id")).
		Column("label").
		Where("label IS NOT NULL").
		Where("label <> ?", "").
		Scan(ctx, &labels); err != nil {
		return fmt.Errorf("reading account labels: %w", err)
	}
	labels = slices.DeleteFunc(labels, func(label migrations.LegacyAccountLabel) bool {
		return slices.Contains(saved, label.AccountID)
	})
	if len(labels) == 0 {
		return nil
	}
	if _, err := bunDB.NewInsert().Model(&labels).Exec(ctx); err != nil {
		return fmt.Errorf("saving account labels: %w", err)
	}
	return nil
}

// markBaselineApplied records only the baseline migration as applied,
// without running its Up() (which would try to CREATE TABLE against a
// schema a legacy-bridged database already has).
func markBaselineApplied(ctx context.Context, migrator *migrate.Migrator) error {
	for _, m := range migrations.Migrations.Sorted() {
		if m.Name == migrations.BaselineName {
			m.GroupID = 1
			return migrator.MarkApplied(ctx, &m)
		}
	}
	return fmt.Errorf("bridge: baseline migration %q not found among registered migrations", migrations.BaselineName)
}

// tableExists reports whether table exists in the database identified by
// dbType, dispatching per-dialect the same way resolveDriver does elsewhere
// in this package.
func tableExists(ctx context.Context, conn *sql.DB, dbType, table string) (bool, error) {
	var query string
	switch dbType {
	case "sqlite":
		query = `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?`
	case "postgres":
		query = `SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1`
	case "mysql":
		query = `SELECT 1 FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?`
	default:
		return false, fmt.Errorf("unknown db type: %s", dbType)
	}
	var exists int
	err := conn.QueryRowContext(ctx, query, table).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
