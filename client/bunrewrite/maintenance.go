// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db/migrations"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// snapshotVersion is the format version written by ExportData. Bump it when
// the format changes without a migration; schema changes are told apart by
// snapshot.Migration. Version 3 added the audit log; snapshots without one
// are still written and read as 2, so older versions can restore them.
const snapshotVersion = 3

// snapshot is the JSON document exchanged by ExportData and ImportData.
// Audit tells an included but empty audit log from none. Tags and rules came
// with migration 10, links became rules with migration 11; the Migration name
// tells snapshots apart.
type snapshot struct {
	Version       int                    `json:"version"`
	ExportedAt    time.Time              `json:"exported_at"`
	Migration     string                 `json:"migration"`
	PublicKeys    []db.PublicKeyModel    `json:"public_keys"`
	Accounts      []db.AccountModel      `json:"accounts"`
	PublicKeyTags []db.PublicKeyTagModel `json:"public_key_tags,omitempty"`
	AccountTags   []db.AccountTagModel   `json:"account_tags,omitempty"`
	Rules         []db.RuleModel         `json:"rules,omitempty"`
	Tags          []db.TagModel          `json:"tags,omitempty"`
	Audit         bool                   `json:"audit,omitempty"`
	AuditLogs     []db.AuditLogModel     `json:"audit_logs,omitempty"`
}

// legacySnapshot reads what older snapshots have that became rules: the
// global flag of keys (before migration 10) and links (before 11).
type legacySnapshot struct {
	PublicKeys []struct {
		ID       int
		IsGlobal bool
	} `json:"public_keys"`
	Links []struct {
		AccountId   int
		PublicKeyId int
		ExpiresAt   sql.NullTime
	} `json:"links"`
}

// upgradeSnapshot turns the global keys and links of an older snapshot into
// rules, numbered after its own.
func upgradeSnapshot(raw []byte, snap *snapshot) error {
	var legacy legacySnapshot
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return err
	}
	next := 0
	for _, r := range snap.Rules {
		next = max(next, r.ID)
	}
	for _, key := range legacy.PublicKeys {
		if key.IsGlobal && key.ID <= 0 {
			return fmt.Errorf("global key without an id")
		}
	}
	for _, l := range legacy.Links {
		if l.PublicKeyId <= 0 || l.AccountId <= 0 {
			return fmt.Errorf("link without a key or account: %d, %d", l.AccountId, l.PublicKeyId)
		}
	}
	add := func(r client.Rule) {
		next++
		r.Id = client.RuleId(next)
		snap.Rules = append(snap.Rules, clientRuleToModel(r))
	}
	for _, key := range legacy.PublicKeys {
		if key.IsGlobal {
			add(client.Rule{PublicKeyId: client.PublicKeyId(key.ID)})
		}
	}
	for _, l := range legacy.Links {
		r := client.Rule{PublicKeyId: client.PublicKeyId(l.PublicKeyId), AccountId: client.AccountId(l.AccountId)}
		if l.ExpiresAt.Valid {
			r.ExpiresAt = l.ExpiresAt.Time
		}
		add(r)
	}
	return nil
}

// auditBatch is how many audit entries a restore inserts per statement.
const auditBatch = 500

// RotateAccountKey implements [client.Client]. The connector leaves the old
// key authorized next to the new one, the new secret is stored, and only then
// does a deploy with the new secret drop the old key. A failure at any point
// leaves a secret in the database that can still log in.
func (c *Client) RotateAccountKey(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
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

	rotateErr := c.rotateAndStore(ctx, con, account, keyType, userRequester, progress)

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
func (c *Client) rotateAndStore(ctx context.Context, con connector.Connector, account client.Account, keyType string, userRequester client.UserRequester, progress chan<- client.ProgressAccount) error {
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
		newSecret, newCache, err = con.RotateKey(ctx, deployData, connectionData, keyType, userRequester, connectorProgress)
	})
	if err != nil {
		return err
	}
	// a refused key type is not a failed contact, so only success is recorded
	c.recordContact(ctx, account.Id, nil)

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

// ProbeAccount implements [client.Client].
func (c *Client) ProbeAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId) ([]client.HostInfo, error) {
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	con, err := connector.Resolve(account.Connector)
	if err != nil {
		return nil, err
	}
	prober, ok := con.(connector.HostProber)
	if !ok {
		return nil, i18n.NewError("errors.client.probe_unsupported", account.Connector)
	}

	if err := c.writeAuditLog(ctx, c.bun, "account.probe.requested", client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
	}); err != nil {
		return nil, i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	probeErr := c.probeAndStore(ctx, con, prober, account, userRequester, progress)

	details := client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port)},
		{Key: "connector", Value: account.Connector},
	}
	if probeErr != nil {
		details = append(details, client.AuditLogDetail{Key: "result", Value: "error"}, client.AuditLogDetail{Key: "error", Value: probeErr.Error()})
	} else {
		details = append(details, client.AuditLogDetail{Key: "result", Value: "success"})
	}
	if err := c.writeAuditLog(context.WithoutCancel(ctx), c.bun, "account.probe", details); err != nil {
		return nil, errors.Join(probeErr, i18n.WrapError(err, "errors.client.audit_write_failed"))
	}
	if probeErr != nil {
		return nil, probeErr
	}
	return c.AccountHostInfo(ctx, id)
}

// probeAndStore runs the connector's host test and stores the cache it
// returns.
func (c *Client) probeAndStore(ctx context.Context, con connector.Connector, prober connector.HostProber, account client.Account, userRequester client.UserRequester, progress chan<- client.ProgressAccount) error {
	deployData, err := c.accountDeployData(ctx, con, account)
	if err != nil {
		return err
	}
	var cache connector.Cache
	forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
		cache, err = prober.ProbeHost(ctx, deployData, accountConnectionData(account), userRequester, connectorProgress)
	})
	if err != nil {
		return err
	}
	// a refused test is not a failed contact, so only success is recorded
	c.recordContact(ctx, account.Id, nil)
	// The target is back as it was; keep what the test found.
	return c.storeConnectorState(context.WithoutCancel(ctx), account.Id, nil, cache)
}

// recordContact notes a contact with the account's host: success resets the
// failure count, a failure (not a cancellation) adds one. Only advice, so a
// failed write is dropped rather than failing an operation that worked.
func (c *Client) recordContact(ctx context.Context, id client.AccountId, opErr error) {
	ctx = context.WithoutCancel(ctx)
	now := time.Now().UTC()
	q := c.bun.NewUpdate().Model((*db.AccountModel)(nil)).Where("id = ?", id)
	switch {
	case opErr == nil:
		q = q.Set("contact_failures = 0").Set("last_contact_at = ?", now)
	case errors.Is(opErr, context.Canceled):
		return
	default:
		q = q.Set("contact_failures = contact_failures + 1").
			Set("last_failure_at = ?", now).
			Set("last_failure_category = ?", errcat.Of(opErr))
	}
	_, _ = q.Exec(ctx)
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
func (c *Client) ExportData(ctx context.Context, w io.Writer, opts client.ExportOptions) error {
	if err := backupDatabaseMigrations(ctx, c.bun); err != nil {
		return err
	}
	registered := registeredBackupMigrations()
	snap := snapshot{Version: 2, ExportedAt: time.Now().UTC(), Migration: registered[len(registered)-1]}

	if err := c.bun.NewSelect().Model(&snap.PublicKeys).Order("id").Scan(ctx); err != nil {
		return err
	}
	if err := c.bun.NewSelect().Model(&snap.Accounts).Order("id").Scan(ctx); err != nil {
		return err
	}
	if err := c.bun.NewSelect().Model(&snap.PublicKeyTags).Order("public_key_id", "tag").Scan(ctx); err != nil {
		return err
	}
	if err := c.bun.NewSelect().Model(&snap.AccountTags).Order("account_id", "tag").Scan(ctx); err != nil {
		return err
	}
	if err := c.bun.NewSelect().Model(&snap.Rules).Order("id").Scan(ctx); err != nil {
		return err
	}
	if err := c.bun.NewSelect().Model(&snap.Tags).Order("name").Scan(ctx); err != nil {
		return err
	}
	if opts.Audit {
		logs, err := c.exportAudit(ctx, opts)
		if err != nil {
			return err
		}
		snap.Version, snap.Audit, snap.AuditLogs = snapshotVersion, true, logs
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(snap)
}

// ImportData implements [client.Client].
func (c *Client) ImportData(ctx context.Context, r io.Reader, full bool) error {
	raw, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	var snap snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return i18n.WrapError(err, "errors.client.backup_invalid")
	}
	if err := upgradeSnapshot(raw, &snap); err != nil {
		return i18n.WrapError(err, "errors.client.backup_invalid")
	}
	if snap.Version == 1 {
		return i18n.NewError("errors.client.backup_legacy")
	}
	if snap.Version != 2 && snap.Version != snapshotVersion {
		return i18n.NewError("errors.client.backup_version", snap.Version)
	}

	// migrations apply in order, so the latest one names the whole schema
	if snap.Migration == "" {
		return i18n.NewError("errors.client.backup_schema_invalid")
	}
	if !slices.Contains(registeredBackupMigrations(), snap.Migration) {
		return i18n.NewError("errors.client.backup_schema_unknown", snap.Migration)
	}

	if err := checkSnapshot(&snap, full); err != nil {
		return i18n.WrapError(err, "errors.client.backup_invalid")
	}

	apply := func(ctx context.Context, idb bun.IDB) error {
		if err := backupDatabaseMigrations(ctx, idb); err != nil {
			return err
		}
		apply, mode := mergeSnapshot, "merge"
		if full {
			apply, mode = restoreSnapshot, "full"
		}
		if err := apply(ctx, idb, snap); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, idb, "data.import", client.AuditLogDetails{
			{Key: "mode", Value: mode},
			{Key: "publicKeys", Value: strconv.Itoa(len(snap.PublicKeys))},
			{Key: "accounts", Value: strconv.Itoa(len(snap.Accounts))},
			{Key: "rules", Value: strconv.Itoa(len(snap.Rules))},
		})
	}

	if _, ok := c.bun.(*bun.DB); ok {
		return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return apply(ctx, tx) })
	}
	return apply(ctx, c.bun)
}

// checkSnapshot normalizes the tags, tag metadata and rules of snap as the
// client would have written them, and rejects what it would not have
// written. A full restore keeps ids, so its tags and rules must name keys
// and accounts of the snapshot.
func checkSnapshot(snap *snapshot, full bool) error {
	for i := range snap.PublicKeyTags {
		tag, err := client.NormalizeTag(snap.PublicKeyTags[i].Tag)
		if err != nil {
			return err
		}
		snap.PublicKeyTags[i].Tag = tag
	}
	snap.PublicKeyTags = slices.CompactFunc(slices.SortedFunc(slices.Values(snap.PublicKeyTags), func(a, b db.PublicKeyTagModel) int {
		return cmp.Or(cmp.Compare(a.PublicKeyId, b.PublicKeyId), cmp.Compare(a.Tag, b.Tag))
	}), func(a, b db.PublicKeyTagModel) bool { return a == b })
	for i := range snap.AccountTags {
		tag, err := client.NormalizeTag(snap.AccountTags[i].Tag)
		if err != nil {
			return err
		}
		snap.AccountTags[i].Tag = tag
	}
	snap.AccountTags = slices.CompactFunc(slices.SortedFunc(slices.Values(snap.AccountTags), func(a, b db.AccountTagModel) int {
		return cmp.Or(cmp.Compare(a.AccountId, b.AccountId), cmp.Compare(a.Tag, b.Tag))
	}), func(a, b db.AccountTagModel) bool { return a == b })
	for i, t := range snap.Tags {
		name, err := client.NormalizeTag(t.Name)
		if err != nil {
			return err
		}
		color, err := client.ParseTagColor(t.Color)
		if err != nil {
			return err
		}
		description, err := client.NormalizeTagDescription(t.Description)
		if err != nil {
			return err
		}
		snap.Tags[i].Name, snap.Tags[i].Color, snap.Tags[i].Description = name, color, description
	}
	keys := make(map[int]bool, len(snap.PublicKeys))
	for _, k := range snap.PublicKeys {
		keys[k.ID] = true
	}
	accounts := make(map[int]bool, len(snap.Accounts))
	for _, a := range snap.Accounts {
		accounts[a.ID] = true
	}
	if full {
		for _, t := range snap.PublicKeyTags {
			if !keys[t.PublicKeyId] {
				return fmt.Errorf("tag %s names key %d the backup does not have", t.Tag, t.PublicKeyId)
			}
		}
		for _, t := range snap.AccountTags {
			if !accounts[t.AccountId] {
				return fmt.Errorf("tag %s names account %d the backup does not have", t.Tag, t.AccountId)
			}
		}
	}
	var rules []client.Rule
	for i, m := range snap.Rules {
		r, err := modelToClientRule(m).Normalize()
		if err != nil {
			return err
		}
		if full && (r.PublicKeyId != 0 && !keys[int(r.PublicKeyId)] || r.AccountId != 0 && !accounts[int(r.AccountId)]) {
			return fmt.Errorf("rule %d names a key or account the backup does not have", m.ID)
		}
		if j := slices.IndexFunc(rules, r.SameTarget); j >= 0 {
			return fmt.Errorf("rules %d and %d name the same keys and accounts", rules[j].Id, m.ID)
		}
		r.Id = client.RuleId(m.ID)
		rules = append(rules, r)
		snap.Rules[i] = clientRuleToModel(r)
	}
	return nil
}

// exportAudit reads the audit log trimmed by opts, oldest first. The id is
// the insertion order; timestamps are compared in Go, as SQLite stores them
// as text that does not sort chronologically.
func (c *Client) exportAudit(ctx context.Context, opts client.ExportOptions) ([]db.AuditLogModel, error) {
	var logs []db.AuditLogModel
	q := c.bun.NewSelect().Model(&logs).OrderExpr("id DESC")
	if opts.AuditSince.IsZero() && opts.AuditMax > 0 {
		q = q.Limit(int64(opts.AuditMax))
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	if !opts.AuditSince.IsZero() {
		logs = slices.DeleteFunc(logs, func(l db.AuditLogModel) bool { return l.Timestamp.Before(opts.AuditSince) })
	}
	if opts.AuditMax > 0 && len(logs) > opts.AuditMax {
		logs = logs[:opts.AuditMax]
	}
	slices.Reverse(logs)
	return logs, nil
}

// backupDatabaseMigrations reads the live migration state and rejects an
// incomplete or incompatible schema before importing or exporting data.
func backupDatabaseMigrations(ctx context.Context, idb bun.IDB) error {
	var names []string
	if err := idb.NewSelect().Table("bun_migrations").
		Column("name").Order("name").Scan(ctx, &names); err != nil {
		return fmt.Errorf("reading database migrations: %w", err)
	}
	if !slices.Equal(names, registeredBackupMigrations()) {
		return i18n.NewError("errors.client.backup_database_schema")
	}
	return nil
}

func registeredBackupMigrations() []string {
	registered := migrations.Migrations.Sorted()
	names := make([]string, len(registered))
	for i, migration := range registered {
		names[i] = migration.Name
	}
	return names
}

// restoreSnapshot wipes keys, accounts, tags and rules, and the audit log if
// the snapshot has one, and inserts the snapshot with its original ids.
func restoreSnapshot(ctx context.Context, idb bun.IDB, snap snapshot) error {
	models := []any{
		(*db.PublicKeyTagModel)(nil), (*db.AccountTagModel)(nil), (*db.RuleModel)(nil), (*db.TagModel)(nil),
		(*db.AccountModel)(nil), (*db.PublicKeyModel)(nil),
	}
	if snap.Audit {
		models = append(models, (*db.AuditLogModel)(nil))
	}
	for _, model := range models {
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
	if len(snap.PublicKeyTags) > 0 {
		if _, err := idb.NewInsert().Model(&snap.PublicKeyTags).Exec(ctx); err != nil {
			return err
		}
	}
	if len(snap.AccountTags) > 0 {
		if _, err := idb.NewInsert().Model(&snap.AccountTags).Exec(ctx); err != nil {
			return err
		}
	}
	if len(snap.Rules) > 0 {
		if _, err := idb.NewInsert().Model(&snap.Rules).Exec(ctx); err != nil {
			return err
		}
	}
	if len(snap.Tags) > 0 {
		if _, err := idb.NewInsert().Model(&snap.Tags).Exec(ctx); err != nil {
			return err
		}
	}
	for batch := range slices.Chunk(snap.AuditLogs, auditBatch) {
		if _, err := idb.NewInsert().Model(&batch).Exec(ctx); err != nil {
			return err
		}
	}

	if idb.Dialect().Name() == dialect.PG {
		// explicit ids do not advance the serial sequences
		tables := []string{"public_keys", "accounts", "rules"}
		if snap.Audit {
			tables = append(tables, "audit_log")
		}
		for _, table := range tables {
			q := fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%[1]s', 'id'), COALESCE(MAX(id), 1), MAX(id) IS NOT NULL) FROM %[1]s", table)
			if _, err := idb.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeSnapshot adds what is missing: keys by algorithm and data, accounts by
// user and host, tags, rules for the same keys and accounts, tag metadata by
// name. Existing rows are left untouched.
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

	for _, tag := range snap.PublicKeyTags {
		keyId, ok := keyIds[tag.PublicKeyId]
		if !ok {
			continue
		}
		tag.PublicKeyId = keyId
		if _, err := idb.NewInsert().Model(&tag).Ignore().Exec(ctx); err != nil {
			return err
		}
	}
	for _, tag := range snap.AccountTags {
		accountId, ok := accountIds[tag.AccountId]
		if !ok {
			continue
		}
		tag.AccountId = accountId
		if _, err := idb.NewInsert().Model(&tag).Ignore().Exec(ctx); err != nil {
			return err
		}
	}

	existing, err := listRules(ctx, idb)
	if err != nil {
		return err
	}
	for _, rule := range snap.Rules {
		if rule.PublicKeyId.Valid {
			keyId, ok := keyIds[int(rule.PublicKeyId.Int64)]
			if !ok {
				continue
			}
			rule.PublicKeyId.Int64 = int64(keyId)
		}
		if rule.AccountId.Valid {
			accountId, ok := accountIds[int(rule.AccountId.Int64)]
			if !ok {
				continue
			}
			rule.AccountId.Int64 = int64(accountId)
		}
		rule.ID = 0
		r := modelToClientRule(rule)
		if slices.ContainsFunc(existing, r.SameTarget) {
			continue
		}
		if _, err := idb.NewInsert().Model(&rule).Exec(ctx); err != nil {
			return err
		}
		existing = append(existing, r)
	}

	for _, tag := range snap.Tags {
		if _, err := idb.NewInsert().Model(&tag).Ignore().Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

// MaintainDatabase implements [client.Client].
func (c *Client) MaintainDatabase(ctx context.Context) error {
	var statements []string
	switch c.bun.Dialect().Name() {
	case dialect.SQLite:
		statements = []string{"VACUUM", "PRAGMA optimize"}
	case dialect.PG:
		statements = []string{"VACUUM (ANALYZE)"}
	case dialect.MySQL:
		statements = []string{"OPTIMIZE TABLE accounts, public_keys, public_key_tags, account_tags, rules, tags, audit_log"}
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
