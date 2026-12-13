// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db/migrations"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// snapshotVersion is the format version written by ExportData.
const snapshotVersion = 2

// snapshot is the JSON document exchanged by ExportData and ImportData.
type snapshot struct {
	Version    int                 `json:"version"`
	ExportedAt time.Time           `json:"exported_at"`
	Migrations []string            `json:"migrations"`
	PublicKeys []db.PublicKeyModel `json:"public_keys"`
	Accounts   []db.AccountModel   `json:"accounts"`
	Links      []db.LinkModel      `json:"links"`
}

// RotateAccountKey implements [client.Client]. The connector leaves the old
// key authorized next to the new one, the new secret is stored, and only then
// does a deploy with the new secret drop the old key. A failure at any point
// leaves a secret in the database that can still log in.
func (c *Client) RotateAccountKey(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId) (err error) {
	done := logOperation(ctx, "account.rotate_key", "account_id", id)
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return err
	}

	con, err := connector.Resolve(account.Connector)
	if err != nil {
		return err
	}

	if err := c.writeAuditLog(ctx, c.bun, "account.rotate_key.requested", client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
	}); err != nil {
		return i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	rotateErr := c.rotateAndStore(ctx, con, account, userRequester, progress)

	details := client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port)},
		{Key: "connector", Value: account.Connector},
	}
	var localized *i18n.LocalizedError
	switch {
	case errors.As(rotateErr, &localized) && localized.MessageID() == "errors.client.rotate_cleanup_pending":
		details = append(details, client.AuditLogDetail{Key: "result", Value: "partial"}, client.AuditLogDetail{Key: "error", Value: rotateErr.Error()})
	case rotateErr != nil:
		details = append(details, client.AuditLogDetail{Key: "result", Value: "error"}, client.AuditLogDetail{Key: "error", Value: rotateErr.Error()})
	default:
		details = append(details, client.AuditLogDetail{Key: "result", Value: "success"})
	}
	if err := c.writeAuditLog(ctx, c.bun, "account.rotate_key", details); err != nil {
		return errors.Join(rotateErr, i18n.WrapError(err, "errors.client.audit_write_failed"))
	}

	return rotateErr
}

// rotateAndStore runs the connector's RotateKey, stores the new secret and
// deploys with it to drop the old key. If storing fails, the new key is
// removed again with the old secret.
func (c *Client) rotateAndStore(ctx context.Context, con connector.Connector, account client.Account, userRequester client.UserRequester, progress chan<- client.ProgressAccount) error {
	deployData, err := c.accountDeployData(ctx, con, account)
	if err != nil {
		return err
	}
	connectionData := accountConnectionData(account)

	var (
		newSecret connector.Secret
		newCache  connector.Cache
	)
	forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
		newSecret, newCache, err = con.RotateKey(ctx, deployData, connectionData, userRequester, connectorProgress)
	})
	if err != nil {
		return err
	}

	// Both keys work on the target now. Cancelling must not keep the new
	// secret from being stored, or the cleanup below from running.
	ctx = context.WithoutCancel(ctx)

	if err := c.storeConnectorState(ctx, account.Id, newSecret, newCache); err != nil {
		var revertErr error
		forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
			_, revertErr = con.Deploy(ctx, deployData, connectionData, userRequester, connectorProgress)
		})
		return errors.Join(i18n.WrapError(err, "errors.client.rotate_store"), revertErr)
	}

	deployData.Secret, deployData.Cache = newSecret, newCache
	var cache connector.Cache
	forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
		cache, err = con.Deploy(ctx, deployData, connectionData, userRequester, connectorProgress)
	})
	if err == nil {
		err = c.storeConnectorState(ctx, account.Id, nil, cache)
	}
	if err != nil {
		return i18n.WrapError(err, "errors.client.rotate_cleanup_pending")
	}
	return nil
}

// storeConnectorState writes the account's connector cache and, if given, its
// secret.
func (c *Client) storeConnectorState(ctx context.Context, id client.AccountId, secret connector.Secret, cache connector.Cache) error {
	model := db.AccountModel{ID: int(id)}
	columns := []string{"connector_cache"}
	if secret != nil {
		serialized, err := secret.Serialize()
		if err != nil {
			return err
		}
		model.ConnectorSecret = serialized
		columns = append(columns, "connector_secret")
	}
	serialized, err := cache.Serialize()
	if err != nil {
		return err
	}
	model.ConnectorCache = serialized

	result, err := c.bun.NewUpdate().Model(&model).Column(columns...).WherePK().Exec(ctx)
	if err != nil {
		return err
	}
	// a new secret always changes the row; MySQL counts only changed rows
	if rows, err := result.RowsAffected(); secret != nil && err == nil && rows == 0 {
		return i18n.NewError("errors.client.account_not_found", id)
	}
	return nil
}

// ExportData implements [client.Client].
func (c *Client) ExportData(ctx context.Context, w io.Writer) (err error) {
	done := logOperation(ctx, "database.export")
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	snap := snapshot{Version: snapshotVersion, ExportedAt: time.Now().UTC()}

	snap.Migrations, err = backupDatabaseMigrations(ctx, c.bun)
	if err != nil {
		return err
	}
	if err := c.bun.NewSelect().Model(&snap.PublicKeys).Order("id").Scan(ctx); err != nil {
		return err
	}
	if err := c.bun.NewSelect().Model(&snap.Accounts).Order("id").Scan(ctx); err != nil {
		return err
	}
	if err := c.bun.NewSelect().Model(&snap.Links).Order("account_id", "public_key_id").Scan(ctx); err != nil {
		return err
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(snap)
}

// ImportData implements [client.Client].
func (c *Client) ImportData(ctx context.Context, r io.Reader, full bool) (err error) {
	done := logOperation(ctx, "database.import", "full", full)
	defer func() { done(err) }()
	var snap snapshot
	if err := json.NewDecoder(r).Decode(&snap); err != nil {
		return i18n.WrapError(err, "errors.client.backup_invalid")
	}
	if snap.Version == 1 {
		return i18n.NewError("errors.client.backup_legacy")
	}
	if snap.Version != snapshotVersion {
		return i18n.NewError("errors.client.backup_version", snap.Version)
	}

	registered := registeredBackupMigrations()
	var unknown []string
	for _, name := range snap.Migrations {
		if !slices.Contains(registered, name) {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		return i18n.NewError("errors.client.backup_schema_unknown", strings.Join(unknown, ", "))
	}
	if len(snap.Migrations) == 0 || len(snap.Migrations) > len(registered) ||
		!slices.Equal(snap.Migrations, registered[:len(snap.Migrations)]) {
		return i18n.NewError("errors.client.backup_schema_invalid")
	}

	ctx, release, err := c.beginOperation(ctx, true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()

	apply := func(ctx context.Context, idb bun.IDB) error {
		if _, err := backupDatabaseMigrations(ctx, idb); err != nil {
			return err
		}
		if full {
			return restoreSnapshot(ctx, idb, snap)
		}
		return mergeSnapshot(ctx, idb, snap)
	}

	if dbBun, ok := c.bun.(*bun.DB); ok {
		return dbBun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return apply(ctx, tx) })
	}
	return apply(ctx, c.bun)
}

// backupDatabaseMigrations reads the live migration state and rejects an
// incomplete or incompatible schema before importing or exporting data.
func backupDatabaseMigrations(ctx context.Context, idb bun.IDB) ([]string, error) {
	var names []string
	if err := idb.NewSelect().Table("bun_migrations").
		Column("name").Order("name").Scan(ctx, &names); err != nil {
		return nil, fmt.Errorf("reading database migrations: %w", err)
	}
	if !slices.Equal(names, registeredBackupMigrations()) {
		return nil, i18n.NewError("errors.client.backup_database_schema")
	}
	return names, nil
}

func registeredBackupMigrations() []string {
	registered := migrations.Migrations.Sorted()
	names := make([]string, len(registered))
	for i, migration := range registered {
		names[i] = migration.Name
	}
	return names
}

// restoreSnapshot wipes keys, accounts and links and inserts the snapshot with
// its original ids.
func restoreSnapshot(ctx context.Context, idb bun.IDB, snap snapshot) error {
	for _, model := range []any{(*db.LinkModel)(nil), (*db.AccountModel)(nil), (*db.PublicKeyModel)(nil)} {
		if _, err := idb.NewDelete().Model(model).Where("1 = 1").Exec(ctx); err != nil {
			return err
		}
	}

	if len(snap.PublicKeys) > 0 {
		if _, err := idb.NewInsert().Model(&snap.PublicKeys).Exec(ctx); err != nil {
			return err
		}
	}
	if len(snap.Accounts) > 0 {
		if _, err := idb.NewInsert().Model(&snap.Accounts).Exec(ctx); err != nil {
			return err
		}
	}
	if len(snap.Links) > 0 {
		if _, err := idb.NewInsert().Model(&snap.Links).Exec(ctx); err != nil {
			return err
		}
	}

	if idb.Dialect().Name() == dialect.PG {
		// explicit ids do not advance the serial sequences
		for _, table := range []string{"public_keys", "accounts"} {
			q := fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%[1]s', 'id'), COALESCE(MAX(id), 1), MAX(id) IS NOT NULL) FROM %[1]s", table)
			if _, err := idb.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeSnapshot adds what is missing: keys by algorithm and data, accounts by
// user and host, links by pair. Existing rows are left untouched.
func mergeSnapshot(ctx context.Context, idb bun.IDB, snap snapshot) error {
	keyIds := make(map[int]int, len(snap.PublicKeys))
	for _, key := range snap.PublicKeys {
		var existing int
		err := idb.NewSelect().Model((*db.PublicKeyModel)(nil)).Column("id").
			Where("algorithm = ?", key.Algorithm).Where("data = ?", key.Data).Limit(1).Scan(ctx, &existing)
		switch {
		case err == nil:
			keyIds[key.ID] = existing
			continue
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}

		oldId := key.ID
		key.ID = 0
		if _, err := idb.NewInsert().Model(&key).Exec(ctx); err != nil {
			return err
		}
		keyIds[oldId] = key.ID
	}

	accountIds := make(map[int]int, len(snap.Accounts))
	for _, account := range snap.Accounts {
		var existing int
		err := idb.NewSelect().Model((*db.AccountModel)(nil)).Column("id").
			Where("username = ?", account.Username).Where("host = ?", account.Host).Scan(ctx, &existing)
		switch {
		case err == nil:
			accountIds[account.ID] = existing
			continue
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}

		oldId := account.ID
		account.ID = 0
		if _, err := idb.NewInsert().Model(&account).Exec(ctx); err != nil {
			return err
		}
		accountIds[oldId] = account.ID
	}

	for _, link := range snap.Links {
		accountId, okAccount := accountIds[link.AccountId]
		keyId, okKey := keyIds[link.PublicKeyId]
		if !okAccount || !okKey {
			continue
		}
		link.AccountId, link.PublicKeyId = accountId, keyId
		if _, err := idb.NewInsert().Model(&link).Ignore().Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

// MaintainDatabase implements [client.Client].
func (c *Client) MaintainDatabase(ctx context.Context) (err error) {
	done := logOperation(ctx, "database.maintain")
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	if err := db.CheckMigrationCompatibility(ctx, c.db); err != nil {
		return err
	}
	var statements []string
	switch c.bun.Dialect().Name() {
	case dialect.SQLite:
		statements = []string{"VACUUM", "PRAGMA optimize"}
	case dialect.PG:
		statements = []string{"VACUUM (ANALYZE)"}
	case dialect.MySQL:
		statements = []string{"OPTIMIZE TABLE accounts, public_keys, links, audit_log"}
	default:
		return fmt.Errorf("unsupported database dialect: %s", c.bun.Dialect().Name())
	}

	for _, statement := range statements {
		if _, err := c.bun.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("%s: %w", statement, err)
		}
	}
	return nil
}
