// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"os/user"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bobg/go-generics/v4/slices"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/slicest"
	"github.com/toeirei/keymaster/v2/util/sshkey"
	"github.com/uptrace/bun"

	// for now, directly import/activate connectors here
	_ "github.com/toeirei/keymaster/v2/connector/ssh"
)

type Client struct {
	config config.Config
	bun    bun.IDB
	// referer names the frontend implementation;
	// it is stamped onto every audit log entry this client writes.
	referer string
	// onboarding is shared with transaction-bound copies.
	onboarding *onboardingSessions
	db         *bun.DB
	operations *db.OperationLock
}

// *[Client] implements [client.Client]
var _ client.Client = (*Client)(nil)

// logOperation records an API call's outcome without sensitive inputs or error text.
func logOperation(ctx context.Context, operation string, attrs ...any) func(error) {
	logger := slog.With("operation", operation).With(attrs...)
	logger.InfoContext(ctx, "operation started")
	return func(err error) {
		if err != nil {
			logger.ErrorContext(ctx, "operation failed")
		} else {
			logger.InfoContext(ctx, "operation completed")
		}
	}
}

// NewBunClient opens a configured client with the given audit referrer.
func NewBunClient(config config.Config, referer string) (*Client, error) {
	dbBun, err := db.Open(config.Database.Type, config.Database.Dsn)
	if err != nil {
		return nil, err
	}

	operations, err := db.NewOperationLock(context.Background(), dbBun)
	if err != nil {
		return nil, errors.Join(err, dbBun.Close())
	}
	return &Client{config: config, bun: dbBun, referer: referer,
		onboarding: newOnboardingSessions(), db: dbBun, operations: operations}, nil
}

// NewDefaultBunClient opens an in-memory client with the given audit referrer.
func NewDefaultBunClient(referer string) (*Client, error) {
	return NewBunClient(config.Config{
		Database: config.ConfigDatabase{Type: "sqlite", Dsn: ":memory:"},
		Language: "de",
	}, referer)
}

func (c *Client) Close(ctx context.Context) error {
	if dbBun, ok := c.bun.(*bun.DB); ok {
		return dbBun.Close()
	}
	// transaction-scoped client: nothing to close.
	return nil
}

func (c *Client) WithTransaction(ctx context.Context, fn func(ctx context.Context, c client.Client) error) (err error) {
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return fn(ctx, &Client{config: c.config, bun: tx, referer: c.referer,
			onboarding: c.onboarding, db: c.db, operations: c.operations})
	})
}

// --- Helper functions ---

// nullTime converts a time.Time into a sql.NullTime, treating the zero value as
// NULL (i.e. "never expires").
func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t, Valid: !t.IsZero()}
}

// nullString converts a string into a sql.NullString, treating the empty string
// as NULL.
func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

// --- Audit logging ---

// auditTime renders an expiry for audit details, mapping the zero value (never
// expires) to "never" instead of a noisy zero timestamp.
func auditTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Format(time.RFC3339)
}

// auditSecret redacts a connector secret for audit details.
func auditSecret(values map[string]string) string {
	fields := make([]string, 0, len(values))
	for key := range values {
		fields = append(fields, key+":"+"<redacted>")
	}
	return strings.Join(fields, ",")
}

// auditIds renders a list of numeric ids as a comma-separated string.
func auditIds[T ~int](ids []T) string {
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = strconv.Itoa(int(id))
	}
	return strings.Join(strs, ", ")
}

// accountOpAuditDetails builds the audit details describing the outcome of a
// deploy/verify operation against a single account. opErr is nil on success.
func accountOpAuditDetails(account client.Account, keyCount int, opErr error) client.AuditLogDetails {
	details := client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(account.Id))},
		{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port)},
		{Key: "connector", Value: account.Connector},
	}
	if opErr != nil {
		return append(details,
			client.AuditLogDetail{Key: "result", Value: "error"},
			client.AuditLogDetail{Key: "error", Value: opErr.Error()},
		)
	}
	return append(details,
		client.AuditLogDetail{Key: "result", Value: "success"},
		client.AuditLogDetail{Key: "keyCount", Value: strconv.Itoa(keyCount)},
	)
}

// writeAuditLog records a single audit log entry through the given handle.
// Callers pass the transaction (tx) from their surrounding RunInTx so the audit
// entry is committed (or rolled back) atomically with the change it documents.
func (c *Client) writeAuditLog(ctx context.Context, idb bun.IDB, action string, details client.AuditLogDetails) error {
	auditLogModel, err := c.newAuditLog(action, details)
	if err != nil {
		return err
	}

	_, err = idb.NewInsert().
		Model(&auditLogModel).
		Exec(ctx)
	return err
}

// newAuditLog builds an audit log entry stamped with now, this host and user.
func (c *Client) newAuditLog(action string, details client.AuditLogDetails) (db.AuditLogModel, error) {
	hostname, err := os.Hostname()
	if err != nil {
		return db.AuditLogModel{}, err
	}

	osUser, err := user.Current()
	if err != nil {
		return db.AuditLogModel{}, err
	}

	username := osUser.Username
	if runtime.GOOS == "windows" {
		usernameParts := strings.Split(username, "\\")
		username = usernameParts[len(usernameParts)-1]
	}

	return db.AuditLogModel{
		Timestamp: time.Now(),
		Username:  username,
		Hostname:  nullString(hostname),
		Referrer:  nullString(c.referer),
		Action:    action,
		Details:   details,
	}, nil
}

// isExpired reports whether an expiry is still active at time now. A NULL/zero
// expiry never expires.
func isExpired(expiresAt sql.NullTime, now time.Time) bool {
	return expiresAt.Valid && now.After(expiresAt.Time)
}

// --- PublicKey Management ---

func modelToClientPublicKey(publicKeyModel db.PublicKeyModel) client.PublicKey {
	publicKey := client.PublicKey{
		Id:          client.PublicKeyId(publicKeyModel.ID),
		Algorithm:   publicKeyModel.Algorithm,
		Data:        publicKeyModel.Data,
		Comment:     publicKeyModel.Comment,
		Description: publicKeyModel.Description,
		IsGlobal:    publicKeyModel.IsGlobal,
	}
	if publicKeyModel.ExpiresAt.Valid {
		publicKey.ExpiresAt = publicKeyModel.ExpiresAt.Time
	}
	return publicKey
}

func (c *Client) CreatePublicKey(ctx context.Context, key string, comment string, description string, isGlobal bool, expiresAt time.Time) (_ client.PublicKey, err error) {
	done := logOperation(ctx, "public_key.create")
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return client.PublicKey{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	// Parse the key to extract algorithm and key data.
	alg, data, _, _, err := sshkey.Parse(key)
	if err != nil {
		return client.PublicKey{}, err
	}

	publicKeyModel := db.PublicKeyModel{
		Algorithm:   alg,
		Data:        data,
		Comment:     comment,
		Description: description,
		IsGlobal:    isGlobal,
		ExpiresAt:   nullTime(expiresAt),
	}

	err = c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().
			Model(&publicKeyModel).
			Exec(ctx); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, tx, "public_key.create", client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(publicKeyModel.ID)},
			{Key: "algorithm", Value: alg},
			{Key: "data", Value: data},
			{Key: "comment", Value: comment},
			{Key: "description", Value: description},
			{Key: "isGlobal", Value: strconv.FormatBool(isGlobal)},
			{Key: "expiresAt", Value: auditTime(expiresAt)},
		})
	})
	if err != nil {
		return client.PublicKey{}, err
	}

	return modelToClientPublicKey(publicKeyModel), nil
}

func (c *Client) GetPublicKey(ctx context.Context, id client.PublicKeyId) (client.PublicKey, error) {
	publicKeyModel := db.PublicKeyModel{ID: int(id)}
	err := c.bun.NewSelect().
		Model(&publicKeyModel).
		WherePK().
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return client.PublicKey{}, i18n.NewError("errors.client.public_key_not_found", id)
	}
	if err != nil {
		return client.PublicKey{}, err
	}

	return modelToClientPublicKey(publicKeyModel), nil
}

func (c *Client) GetPublicKeys(ctx context.Context, ids ...client.PublicKeyId) ([]client.PublicKey, error) {
	var publicKeysModel []*db.PublicKeyModel
	err := c.bun.NewSelect().
		Model(&publicKeysModel).
		Where("id IN (?)", bun.List(ids)).
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	publicKeys := slices.Map(publicKeysModel, func(publicKeyModel *db.PublicKeyModel) client.PublicKey {
		return modelToClientPublicKey(*publicKeyModel)
	})

	if len(publicKeys) != len(ids) {
		publicKeyIds := slices.Map(publicKeys, func(publicKey client.PublicKey) client.PublicKeyId { return publicKey.Id })
		missingIds := slices.Map(slices.Filter(ids, func(id client.PublicKeyId) bool {
			return !slices.Contains(publicKeyIds, id)
		}), func(id client.PublicKeyId) string { return fmt.Sprint(id) })
		return nil, i18n.NewError("errors.client.public_keys_not_found", strings.Join(missingIds, ", "))
	}

	return publicKeys, nil
}

func (c *Client) ListPublicKeys(ctx context.Context) ([]client.PublicKey, error) {
	var publicKeysModel []*db.PublicKeyModel
	err := c.bun.NewSelect().
		Model(&publicKeysModel).
		OrderExpr("lower(comment), id").
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	return slices.Map(publicKeysModel, func(publicKeyModel *db.PublicKeyModel) client.PublicKey {
		return modelToClientPublicKey(*publicKeyModel)
	}), nil
}

func (c *Client) ListPublicKeysLinkedToAccount(ctx context.Context, accountId client.AccountId, expired bool) ([]client.PublicKey, error) {
	now := time.Now()

	// Resolve the account's links. Unless expired links were requested, a link
	// only counts while active (a NULL expires_at never expires).
	var linkModels []db.LinkModel
	linkQuery := c.bun.NewSelect().
		Model(&linkModels).
		Where("account_id = ?", int(accountId))
	if !expired {
		linkQuery = linkQuery.Where("(expires_at IS NULL OR expires_at > ?)", now)
	}
	if err := linkQuery.Scan(ctx); err != nil {
		return nil, err
	}

	publicKeyIds := slices.Map(linkModels, func(link db.LinkModel) int { return link.PublicKeyId })

	// Fetch the linked keys plus all global keys. A global key still respects
	// its own expiry (a NULL expires_at never expires); linked keys are included
	// regardless of their own expiry because the link's expiry already gates them.
	var publicKeysModel []*db.PublicKeyModel
	query := c.bun.NewSelect().Model(&publicKeysModel).
		WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			q = q.Where("is_global = ?", true)
			if !expired {
				q = q.Where("(expires_at IS NULL OR expires_at > ?)", now)
			}
			return q
		})

	if len(publicKeyIds) > 0 {
		query = query.WhereOr("id IN (?)", bun.List(publicKeyIds))
	}

	if err := query.Scan(ctx); err != nil {
		return nil, err
	}

	return slices.Map(publicKeysModel, func(publicKeyModel *db.PublicKeyModel) client.PublicKey {
		return modelToClientPublicKey(*publicKeyModel)
	}), nil
}

func (c *Client) UpdatePublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, isGlobal bool, expiresAt time.Time) (_ client.PublicKey, err error) {
	done := logOperation(ctx, "public_key.update", "key_id", id)
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return client.PublicKey{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	publicKeyModel := db.PublicKeyModel{
		ID:          int(id),
		Comment:     comment,
		Description: description,
		IsGlobal:    isGlobal,
		ExpiresAt:   nullTime(expiresAt),
	}

	var updated client.PublicKey
	err = c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewUpdate().
			Model(&publicKeyModel).
			Column("comment", "description", "is_global", "expires_at").
			WherePK().
			Exec(ctx)
		if err != nil {
			return err
		}

		rowsAffected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if rowsAffected == 0 {
			return i18n.NewError("errors.client.public_key_not_found", id)
		}

		// re-read within the transaction to return the full, current row
		updatedModel := db.PublicKeyModel{ID: int(id)}
		if err := tx.NewSelect().
			Model(&updatedModel).
			WherePK().
			Scan(ctx); err != nil {
			return err
		}
		updated = modelToClientPublicKey(updatedModel)

		return c.writeAuditLog(ctx, tx, "public_key.update", client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(int(id))},
			{Key: "comment", Value: comment},
			{Key: "description", Value: description},
			{Key: "isGlobal", Value: strconv.FormatBool(isGlobal)},
			{Key: "expiresAt", Value: auditTime(expiresAt)},
		})
	})
	if err != nil {
		return client.PublicKey{}, err
	}

	return updated, nil
}

func (c *Client) DeletePublicKeys(ctx context.Context, ids ...client.PublicKeyId) (err error) {
	done := logOperation(ctx, "public_key.delete", "count", len(ids))
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// SQLite does not enforce the links foreign keys, so cascade explicitly.
		if _, err := tx.NewDelete().
			Model((*db.LinkModel)(nil)).
			Where("public_key_id IN (?)", bun.List(ids)).
			Exec(ctx); err != nil {
			return err
		}

		res, err := tx.NewDelete().
			Model((*db.PublicKeyModel)(nil)).
			Where("id IN (?)", bun.List(ids)).
			Exec(ctx)
		if err != nil {
			return err
		}

		rowsAffected, err := res.RowsAffected()
		if err != nil {
			return err
		}

		unaffectedRows := int64(len(ids)) - rowsAffected
		if unaffectedRows > 0 {
			return i18n.NewError("errors.client.public_keys_delete_missing", unaffectedRows)
		}

		return c.writeAuditLog(ctx, tx, "public_key.delete", client.AuditLogDetails{
			{Key: "ids", Value: auditIds(ids)},
		})
	})
}

// --- Account Management ---

func modelToClientAccount(accountModel db.AccountModel) (client.Account, error) {
	conn, err := connector.Resolve(accountModel.Connector)
	if err != nil {
		return client.Account{}, err
	}

	secret, err := conn.ParseSecret(accountModel.ConnectorSecret)
	if err != nil {
		return client.Account{}, err
	}

	return client.Account{
		Id:              client.AccountId(accountModel.ID),
		Username:        accountModel.Username,
		Host:            accountModel.Host,
		Port:            accountModel.Port,
		Description:     accountModel.Description,
		Serial:          accountModel.Serial,
		Connector:       accountModel.Connector,
		ConnectorSecret: secret,
		IsActive:        accountModel.IsActive,
	}, nil
}

// serializeSecret turns the per-field values a UI collected into the JSON the
// connector_secret column stores, using the connector that owns its shape.
func serializeSecret(connectorKey string, values map[string]string) (string, error) {
	con, err := connector.Resolve(connectorKey)
	if err != nil {
		return "", err
	}
	secret, err := con.ParseSecretFromValues(values)
	if err != nil {
		return "", err
	}
	return secret.Serialize()
}

func (c *Client) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (_ client.Account, err error) {
	done := logOperation(ctx, "account.create")
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return client.Account{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	serializedSecret, err := serializeSecret(connectorKey, connectorSecret)
	if err != nil {
		return client.Account{}, err
	}

	accountModel := db.AccountModel{
		Username:        username,
		Host:            host,
		Port:            port,
		Description:     description,
		IsActive:        true,
		IsDirty:         true,
		Connector:       connectorKey,
		ConnectorSecret: serializedSecret,
	}

	err = c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().
			Model(&accountModel).
			Exec(ctx); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, tx, "account.create", client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(accountModel.ID)},
			{Key: "username", Value: username},
			{Key: "host", Value: host},
			{Key: "port", Value: strconv.Itoa(port)},
			{Key: "description", Value: description},
			{Key: "connector", Value: connectorKey},
			{Key: "connectorSecret", Value: auditSecret(connectorSecret)},
		})
	})
	if err != nil {
		return client.Account{}, err
	}

	return modelToClientAccount(accountModel)
}

func (c *Client) GetAccount(ctx context.Context, id client.AccountId) (client.Account, error) {
	accountModel := db.AccountModel{ID: int(id)}
	err := c.bun.NewSelect().
		Model(&accountModel).
		WherePK().
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return client.Account{}, i18n.NewError("errors.client.account_not_found", id)
	}
	if err != nil {
		return client.Account{}, err
	}

	return modelToClientAccount(accountModel)
}

func (c *Client) GetAccounts(ctx context.Context, ids ...client.AccountId) ([]client.Account, error) {
	var accountModels []*db.AccountModel
	err := c.bun.NewSelect().
		Model(&accountModels).
		Where("id IN (?)", bun.List(ids)).
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	accounts, err := slicest.MapX(accountModels, func(accountModel *db.AccountModel) (client.Account, error) {
		return modelToClientAccount(*accountModel)
	})
	if err != nil {
		return nil, err
	}

	if len(accounts) != len(ids) {
		accountIds := slices.Map(accounts, func(account client.Account) client.AccountId { return account.Id })
		missingIds := slices.Map(slices.Filter(ids, func(id client.AccountId) bool {
			return !slices.Contains(accountIds, id)
		}), func(id client.AccountId) string { return fmt.Sprint(id) })
		return nil, i18n.NewError("errors.client.accounts_not_found", strings.Join(missingIds, ", "))
	}

	return accounts, nil
}

func (c *Client) ListAccounts(ctx context.Context) ([]client.Account, error) {
	var accountModels []*db.AccountModel
	err := c.bun.NewSelect().
		Model(&accountModels).
		OrderExpr("id").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(accountModels, func(i, j int) bool {
		return hostLess(accountModels[i].Host, accountModels[j].Host)
	})

	return slicest.MapX(accountModels, func(accountModel *db.AccountModel) (client.Account, error) {
		return modelToClientAccount(*accountModel)
	})
}

// hostLess orders IP addresses numerically and ahead of hostnames, which are
// ordered case-insensitively.
func hostLess(a, b string) bool {
	ipA, errA := netip.ParseAddr(a)
	ipB, errB := netip.ParseAddr(b)
	switch {
	case errA == nil && errB == nil:
		return ipA.Compare(ipB) < 0
	case errA == nil:
		return true
	case errB == nil:
		return false
	}
	return strings.ToLower(a) < strings.ToLower(b)
}

func (c *Client) ListAccountsDirty(ctx context.Context) ([]client.Account, error) {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}

	var ids []int
	for _, account := range accounts {
		if account.IsActive {
			ids = append(ids, int(account.Id))
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	var cacheModels []db.AccountModel
	if err := c.bun.NewSelect().Model(&cacheModels).
		Column("id", "connector_cache").Where("id IN (?)", bun.List(ids)).Scan(ctx); err != nil {
		return nil, err
	}
	caches := make(map[int]string, len(cacheModels))
	for _, model := range cacheModels {
		caches[model.ID] = model.ConnectorCache
	}

	now := time.Now()
	links, err := c.deployLinks(ctx, ids, now)
	if err != nil {
		return nil, err
	}
	globalKeys, err := c.deployGlobalKeys(ctx, now)
	if err != nil {
		return nil, err
	}
	linksByAccount := make(map[int][]db.LinkModel)
	for _, link := range links {
		linksByAccount[link.AccountId] = append(linksByAccount[link.AccountId], link)
	}

	var dirty []client.Account
	for _, account := range accounts {
		if !account.IsActive {
			continue
		}
		rawCache, found := caches[int(account.Id)]
		con, resolveErr := connector.Resolve(account.Connector)
		if !found || resolveErr != nil {
			dirty = append(dirty, account)
			continue
		}
		cache, cacheErr := con.ParseCache(rawCache)
		if cacheErr != nil {
			dirty = append(dirty, account)
			continue
		}
		data := connector.DeployData{
			Records:         deployRecords(globalKeys, linksByAccount[int(account.Id)]),
			Secret:          account.ConnectorSecret,
			Cache:           cache,
			SystemKeySerial: account.Serial,
		}
		valid, verifyErr := con.VerifyOffline(ctx, data)
		if verifyErr != nil || !valid {
			dirty = append(dirty, account)
		}
	}
	return dirty, nil
}

func (c *Client) ListAccountsLinkedToPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Account, error) {
	// A global key applies to every account, as long as the key has not expired.
	publicKey, err := c.GetPublicKey(ctx, publicKeyId)
	if err != nil {
		return nil, err
	}
	if publicKey.IsGlobal {
		if expired || !isExpired(nullTime(publicKey.ExpiresAt), time.Now()) {
			return c.ListAccounts(ctx)
		}
		return []client.Account{}, nil
	}

	var linkModels []db.LinkModel
	err = c.bun.NewSelect().
		Model(&linkModels).
		Where("public_key_id = ?", int(publicKeyId)).
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	accountIds := slices.Map(
		slices.Filter(linkModels, func(link db.LinkModel) bool {
			return expired || !isExpired(link.ExpiresAt, now)
		}),
		func(link db.LinkModel) client.AccountId { return client.AccountId(link.AccountId) },
	)

	if len(accountIds) == 0 {
		return []client.Account{}, nil
	}

	return c.GetAccounts(ctx, accountIds...)
}

func (c *Client) UpdateAccount(ctx context.Context, id client.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (_ client.Account, err error) {
	done := logOperation(ctx, "account.update", "account_id", id)
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return client.Account{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	serializedSecret, err := serializeSecret(connectorKey, connectorSecret)
	if err != nil {
		return client.Account{}, err
	}

	accountModel := db.AccountModel{
		ID:              int(id),
		Username:        username,
		Host:            host,
		Port:            port,
		Description:     description,
		Connector:       connectorKey,
		ConnectorSecret: serializedSecret,
	}

	err = c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// update account
		_, err := tx.NewUpdate().
			Model(&accountModel).
			Column("username", "host", "port", "description", "connector", "connector_secret").
			WherePK().
			Exec(ctx)
		if err != nil {
			return err
		}

		err = tx.NewSelect().
			Model(&accountModel).
			WherePK().
			Scan(ctx)
		if err != nil {
			return err
		}

		return c.writeAuditLog(ctx, tx, "account.update", client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(int(id))},
			{Key: "username", Value: username},
			{Key: "host", Value: host},
			{Key: "port", Value: strconv.Itoa(port)},
			{Key: "description", Value: description},
			{Key: "connector", Value: connectorKey},
			{Key: "connectorSecret", Value: auditSecret(connectorSecret)},
		})
	})
	if err != nil {
		return client.Account{}, err
	}

	return modelToClientAccount(accountModel)
}

func (c *Client) SetAccountActive(ctx context.Context, id client.AccountId, active bool) (_ client.Account, err error) {
	done := logOperation(ctx, "account.set_active", "account_id", id, "active", active)
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return client.Account{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	accountModel := db.AccountModel{ID: int(id)}

	err = c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewUpdate().
			Model((*db.AccountModel)(nil)).
			Set("is_active = ?", active).
			Where("id = ?", int(id)).
			Exec(ctx)
		if err != nil {
			return err
		}
		rowsAffected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if rowsAffected == 0 {
			return i18n.NewError("errors.client.account_not_found", id)
		}

		if err := tx.NewSelect().Model(&accountModel).WherePK().Scan(ctx); err != nil {
			return err
		}

		return c.writeAuditLog(ctx, tx, "account.set_active", client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(int(id))},
			{Key: "active", Value: strconv.FormatBool(active)},
		})
	})
	if err != nil {
		return client.Account{}, err
	}

	return modelToClientAccount(accountModel)
}

func (c *Client) DeleteAccounts(ctx context.Context, ids ...client.AccountId) (err error) {
	done := logOperation(ctx, "account.delete", "count", len(ids))
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// SQLite does not enforce the links foreign keys, so cascade explicitly.
		if _, err := tx.NewDelete().
			Model((*db.LinkModel)(nil)).
			Where("account_id IN (?)", bun.List(ids)).
			Exec(ctx); err != nil {
			return err
		}

		res, err := tx.NewDelete().
			Model((*db.AccountModel)(nil)).
			Where("id IN (?)", bun.List(ids)).
			Exec(ctx)
		if err != nil {
			return err
		}

		rowsAffected, err := res.RowsAffected()
		if err != nil {
			return err
		}

		unaffectedRows := int64(len(ids)) - rowsAffected
		if unaffectedRows > 0 {
			return i18n.NewError("errors.client.accounts_delete_missing", unaffectedRows)
		}

		return c.writeAuditLog(ctx, tx, "account.delete", client.AuditLogDetails{
			{Key: "ids", Value: auditIds(ids)},
		})
	})
}

func (c *Client) IsAccountDirty(ctx context.Context, account client.Account) (bool, error) {
	con, err := connector.Resolve(account.Connector)
	if err != nil {
		return true, err
	}

	deployData, err := c.accountDeployData(ctx, con, account)
	if err != nil {
		return true, err
	}

	valid, err := con.VerifyOffline(ctx, deployData)
	if err != nil {
		return true, err
	}

	return !valid, nil
}

// --- Link Management ---

func modelToClientLink(linkModel db.LinkModel) client.Link {
	link := client.Link{
		AccountId:   client.AccountId(linkModel.AccountId),
		PublicKeyId: client.PublicKeyId(linkModel.PublicKeyId),
	}
	if linkModel.ExpiresAt.Valid {
		link.ExpiresAt = linkModel.ExpiresAt.Time
	}
	return link
}

func (c *Client) CreateLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (_ client.Link, err error) {
	done := logOperation(ctx, "link.create", "account_id", accountId, "key_id", publicKeyId)
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return client.Link{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	linkModel := db.LinkModel{
		AccountId:   int(accountId),
		PublicKeyId: int(publicKeyId),
		ExpiresAt:   nullTime(expiresAt),
	}

	err = c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().
			Model(&linkModel).
			Exec(ctx); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, tx, "link.create", client.AuditLogDetails{
			{Key: "accountId", Value: strconv.Itoa(int(accountId))},
			{Key: "publicKeyId", Value: strconv.Itoa(int(publicKeyId))},
			{Key: "expiresAt", Value: auditTime(expiresAt)},
		})
	})
	if err != nil {
		return client.Link{}, err
	}

	return modelToClientLink(linkModel), nil
}

func (c *Client) GetLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId) (client.Link, error) {
	linkModel := db.LinkModel{AccountId: int(accountId), PublicKeyId: int(publicKeyId)}
	err := c.bun.NewSelect().
		Model(&linkModel).
		WherePK().
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return client.Link{}, i18n.NewError("errors.client.link_not_found", accountId, publicKeyId)
	}
	if err != nil {
		return client.Link{}, err
	}

	return modelToClientLink(linkModel), nil
}

// ListLinks implements [client.Client].
func (c *Client) ListLinks(ctx context.Context, expired bool) ([]client.Link, error) {
	var linkModels []*db.LinkModel
	if err := c.bun.NewSelect().Model(&linkModels).Scan(ctx); err != nil {
		return nil, err
	}
	return filterLinkModels(linkModels, expired), nil
}

func (c *Client) ListLinksForAccount(ctx context.Context, accountId client.AccountId, expired bool) ([]client.Link, error) {
	var linkModels []*db.LinkModel
	err := c.bun.NewSelect().
		Model(&linkModels).
		Where("account_id = ?", int(accountId)).
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	return filterLinkModels(linkModels, expired), nil
}

func (c *Client) ListLinksForPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Link, error) {
	var linkModels []*db.LinkModel
	err := c.bun.NewSelect().
		Model(&linkModels).
		Where("public_key_id = ?", int(publicKeyId)).
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	return filterLinkModels(linkModels, expired), nil
}

func filterLinkModels(linkModels []*db.LinkModel, expired bool) []client.Link {
	now := time.Now()
	return slices.Map(
		slices.Filter(linkModels, func(link *db.LinkModel) bool {
			return expired || !isExpired(link.ExpiresAt, now)
		}),
		func(linkModel *db.LinkModel) client.Link {
			return modelToClientLink(*linkModel)
		},
	)
}

func (c *Client) UpdateLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (_ client.Link, err error) {
	done := logOperation(ctx, "link.update", "account_id", accountId, "key_id", publicKeyId)
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return client.Link{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	linkModel := db.LinkModel{
		AccountId:   int(accountId),
		PublicKeyId: int(publicKeyId),
		ExpiresAt:   nullTime(expiresAt),
	}

	err = c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// account_id and public_key_id form the primary key, so only expiry is mutable.
		res, err := tx.NewUpdate().
			Model(&linkModel).
			Column("expires_at").
			WherePK().
			Exec(ctx)
		if err != nil {
			return err
		}

		rowsAffected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if rowsAffected == 0 {
			return i18n.NewError("errors.client.link_not_found", accountId, publicKeyId)
		}

		return c.writeAuditLog(ctx, tx, "link.update", client.AuditLogDetails{
			{Key: "accountId", Value: strconv.Itoa(int(accountId))},
			{Key: "publicKeyId", Value: strconv.Itoa(int(publicKeyId))},
			{Key: "expiresAt", Value: auditTime(expiresAt)},
		})
	})
	if err != nil {
		return client.Link{}, err
	}

	return modelToClientLink(linkModel), nil
}

func (c *Client) DeleteLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId) (err error) {
	done := logOperation(ctx, "link.delete", "account_id", accountId, "key_id", publicKeyId)
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewDelete().
			Model((*db.LinkModel)(nil)).
			Where("account_id = ?", int(accountId)).
			Where("public_key_id = ?", int(publicKeyId)).
			Exec(ctx)
		if err != nil {
			return err
		}

		rowsAffected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if rowsAffected == 0 {
			return i18n.NewError("errors.client.link_not_found", accountId, publicKeyId)
		}

		return c.writeAuditLog(ctx, tx, "link.delete", client.AuditLogDetails{
			{Key: "accountId", Value: strconv.Itoa(int(accountId))},
			{Key: "publicKeyId", Value: strconv.Itoa(int(publicKeyId))},
		})
	})
}

// --- Deploy & Verify ---

// accountConnectorCache reads an account's serialized connector cache, which
// deploy and verify own and [client.Account] therefore does not carry.
func (c *Client) accountConnectorCache(ctx context.Context, id client.AccountId) (string, error) {
	var rawCache string
	err := c.bun.NewSelect().
		Model((*db.AccountModel)(nil)).
		Column("connector_cache").
		Where("id = ?", int(id)).
		Scan(ctx, &rawCache)
	if errors.Is(err, sql.ErrNoRows) {
		return "", i18n.NewError("errors.client.account_not_found", id)
	}
	return rawCache, err
}

func (c *Client) accountDeployData(ctx context.Context, con connector.Connector, account client.Account) (connector.DeployData, error) {
	rawCache, err := c.accountConnectorCache(ctx, account.Id)
	if err != nil {
		return connector.DeployData{}, err
	}

	cache, err := con.ParseCache(rawCache)
	if err != nil {
		return connector.DeployData{}, err
	}

	now := time.Now()
	linkModels, err := c.deployLinks(ctx, []int{int(account.Id)}, now)
	if err != nil {
		return connector.DeployData{}, err
	}
	globalPublicKeyModels, err := c.deployGlobalKeys(ctx, now)
	if err != nil {
		return connector.DeployData{}, err
	}

	return connector.DeployData{
		Records:         deployRecords(globalPublicKeyModels, linkModels),
		Secret:          account.ConnectorSecret,
		Cache:           cache,
		SystemKeySerial: account.Serial,
	}, nil
}

func (c *Client) deployLinks(ctx context.Context, accountIDs []int, now time.Time) ([]db.LinkModel, error) {
	var linkModels []db.LinkModel
	err := c.bun.NewSelect().
		Model(&linkModels).
		Relation("PublicKey").
		Where("link_model.account_id IN (?)", bun.List(accountIDs)).
		Where("(link_model.expires_at IS NULL OR link_model.expires_at > ?)", now).
		Where("public_key.id IS NOT NULL").
		Where("(public_key.expires_at IS NULL OR public_key.expires_at > ?)", now).
		Where("public_key.is_global = ?", false).
		Scan(ctx)
	return linkModels, err
}

func (c *Client) deployGlobalKeys(ctx context.Context, now time.Time) ([]db.PublicKeyModel, error) {
	var globalPublicKeyModels []db.PublicKeyModel
	err := c.bun.NewSelect().
		Model(&globalPublicKeyModels).
		Where("(expires_at IS NULL OR expires_at > ?)", now).
		Where("is_global = ?", true).
		Scan(ctx)
	return globalPublicKeyModels, err
}

func deployRecords(globalPublicKeyModels []db.PublicKeyModel, linkModels []db.LinkModel) []connector.DeployRecord {
	globalRecords := slicest.Map(globalPublicKeyModels, func(publicKeyModel db.PublicKeyModel) connector.DeployRecord {
		var expiresAt time.Time
		if publicKeyModel.ExpiresAt.Valid {
			expiresAt = publicKeyModel.ExpiresAt.Time
		}
		return connector.DeployRecord{
			Algorithm: publicKeyModel.Algorithm,
			Data:      publicKeyModel.Data,
			Comment:   publicKeyModel.Comment,
			IsGlobal:  publicKeyModel.IsGlobal,
			ExpiresAt: expiresAt,
		}
	})

	localRecords := slicest.Map(linkModels, func(linkModel db.LinkModel) connector.DeployRecord {
		var expiresAt time.Time
		// the effective expiry is the earlier of the link's and the key's
		for _, t := range []sql.NullTime{linkModel.ExpiresAt, linkModel.PublicKey.ExpiresAt} {
			if t.Valid && (expiresAt.IsZero() || t.Time.Before(expiresAt)) {
				expiresAt = t.Time
			}
		}
		return connector.DeployRecord{
			Algorithm: linkModel.PublicKey.Algorithm,
			Data:      linkModel.PublicKey.Data,
			Comment:   linkModel.PublicKey.Comment,
			IsGlobal:  linkModel.PublicKey.IsGlobal,
			ExpiresAt: expiresAt,
		}
	})

	return append(globalRecords, localRecords...)
}

func accountConnectionData(account client.Account) connector.ConnectionData {
	return connector.ConnectionData{
		User: account.Username,
		Host: account.Host,
		Port: account.Port,
	}
}

type connectorOperation func(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (ok bool, newCache connector.Cache, err error)

type accountProgressUpdate struct {
	accountId client.AccountId
	progress  client.ProgressAccountWithError
}

// runAccounts resolves each account's connector, runs the given operation
// (deploy or verify), and forwards every connector progress update into a
// shared aggregate snapshot sent on the caller-provided progress channel. It
// blocks until all accounts have been processed; per-account failures are
// carried in the snapshot, while the returned error reports operation-level
// failures (account lookup or the initial "requested" audit write). The caller
// owns progress and must close it. action is the audit action base (e.g.
// "account.deploy") recorded for the request and each account's outcome.
//
// The per-account operations run concurrently and each writes its own audit
// entry through c.bun, so this must be called on a pooled *bun.DB client, never
// on a transaction-bound one (a bun.Tx is not safe for concurrent use).
func (c *Client) runAccounts(ctx context.Context, selectOp func(connector.Connector) connectorOperation, action string, userRequester connector.UserRequester, progress chan<- client.ProgressAccounts, concurrent int, accountIds ...client.AccountId) (err error) {
	logger := slog.With("operation", action, "requested_count", len(accountIds))
	logger.InfoContext(ctx, "batch started")
	defer func() {
		if err != nil {
			logger.ErrorContext(ctx, "batch failed")
		}
	}()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	accounts, err := c.GetAccounts(ctx, accountIds...)
	if err != nil {
		return err
	}

	// Record the request up front. If we cannot even record that the operation was requested, refuse to run it
	if err := c.writeAuditLog(ctx, c.bun, action+".requested", client.AuditLogDetails{
		{Key: "accountIds", Value: auditIds(accountIds)},
	}); err != nil {
		return i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	if concurrent <= 0 {
		concurrent = len(accountIds)
	}
	semaphore := make(chan struct{}, concurrent)

	progressMap := slicest.ToMap(accounts, func(account client.Account) (client.AccountId, *client.ProgressAccountWithError) {
		return account.Id, &client.ProgressAccountWithError{Progress: 0, Status: i18n.Text("client.status.not_started")}
	})

	accountProgressChan := make(chan accountProgressUpdate, concurrent)

	var wg sync.WaitGroup
	for _, account := range accounts {
		wg.Add(1)
		go func(account client.Account) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
			case <-ctx.Done():
				accountProgressChan <- accountProgressUpdate{account.Id, client.ProgressAccountWithError{
					ProgressAccount: client.ProgressAccount{Progress: 1, Status: i18n.Text("client.status.canceled")},
					Err:             ctx.Err(),
				}}
				return
			}
			defer func() { <-semaphore }()

			if err := ctx.Err(); err != nil {
				accountProgressChan <- accountProgressUpdate{account.Id, client.ProgressAccountWithError{
					ProgressAccount: client.ProgressAccount{Progress: 1, Status: i18n.Text("client.status.canceled")},
					Err:             err,
				}}
				return
			}
			c.runAccount(ctx, account, selectOp, action, accountProgressChan, userRequester)
		}(account)
	}

	go func() {
		wg.Wait()
		close(accountProgressChan)
	}()

	for accountProgress := range accountProgressChan {
		*progressMap[accountProgress.accountId] = accountProgress.progress
		snapshot := make(map[client.AccountId]*client.ProgressAccountWithError, len(progressMap))
		for id, p := range progressMap {
			copy := *p
			snapshot[id] = &copy
		}
		progress <- client.ProgressAccounts{Accounts: snapshot}
	}

	failed := 0
	for _, p := range progressMap {
		if p.Err != nil {
			failed++
		}
	}
	logger.InfoContext(ctx, "batch processed", "account_count", len(accounts), "failed_count", failed)
	return nil
}

// runAccount performs the connector operation for a single account, streaming
// its progress into the shared aggregate. Any failure to reach the connector is
// reported as an error status on that account rather than aborting the batch.
// Once the operation resolves, its outcome is recorded under action. The remote
// side effect has already happened by then, so a failed audit write cannot be
// rolled back: it is surfaced as an error on this account's progress instead.
func (c *Client) runAccount(ctx context.Context, account client.Account, selectOp func(connector.Connector) connectorOperation, action string, progressChanAccount chan accountProgressUpdate, userRequester connector.UserRequester) {
	logger := slog.With("operation", action, "account_id", account.Id)
	logger.InfoContext(ctx, "account operation started")
	sendProgress := func(progress client.ProgressAccountWithError) {
		progressChanAccount <- accountProgressUpdate{
			account.Id,
			progress,
		}
	}

	fail := func(err error) {
		sendProgress(client.ProgressAccountWithError{
			Progress: 1,
			Status:   i18n.Text("client.status.error"),
			Err:      err,
		})
	}

	// runOp funnels every terminal path (connector unreachable, deploy-data
	// failure, drift, or normal completion) into a single return so the outcome
	// is audited exactly once. It returns the number of keys involved and the
	// operation error, if any.
	runOp := func() (int, error) {
		con, err := connector.Resolve(account.Connector)
		if err != nil {
			fail(err)
			return 0, err
		}

		deployData, err := c.accountDeployData(ctx, con, account)
		if err != nil {
			fail(err)
			return 0, err
		}

		connectorProgress := make(chan connector.Progress)
		var ok bool
		var cache connector.Cache
		go func() {
			defer close(connectorProgress)
			ok, cache, err = selectOp(con)(ctx, deployData, accountConnectionData(account), userRequester, connectorProgress)
		}()
		for cp := range connectorProgress {
			sendProgress(client.ProgressAccountWithError{ProgressAccount: cp})
		}
		if err != nil {
			fail(err)
			return 0, err
		}

		serializedCache, err := cache.Serialize()
		if err != nil {
			fail(err)
			return 0, err
		}

		_, err = c.bun.NewUpdate().
			Model(&db.AccountModel{ID: int(account.Id), ConnectorCache: serializedCache}).
			Column("connector_cache").
			WherePK().
			Exec(ctx)
		if err != nil {
			fail(err)
			return 0, err
		}

		if !ok {
			// A verify mismatch is a per-account failure, not a connector error.
			err := i18n.NewError("errors.client.out_of_sync")
			fail(err)
			return len(deployData.Records), err
		}

		return len(deployData.Records), nil
	}

	keyCount, opErr := runOp()

	if auditErr := c.writeAuditLog(ctx, c.bun, action, accountOpAuditDetails(account, keyCount, opErr)); auditErr != nil {
		logger.ErrorContext(ctx, "account operation audit failed")
		sendProgress(client.ProgressAccountWithError{
			Progress: 1,
			Status:   i18n.Text("client.status.error"),
			Err:      errors.Join(opErr, i18n.WrapError(auditErr, "errors.client.audit_write_failed")),
		})
	} else if opErr != nil {
		logger.ErrorContext(ctx, "account operation failed")
	} else {
		logger.InfoContext(ctx, "account operation completed", "key_count", keyCount)
	}
}

// projectSingleAccount runs a batch operation for one account and projects the
// aggregate progress down onto that account's single-account channel, returning
// its terminal error joined with any operation-level error. The caller owns progress.
func projectSingleAccount(accountId client.AccountId, progress chan<- client.ProgressAccount, run func(chan<- client.ProgressAccounts) error) error {
	accountsProgress := make(chan client.ProgressAccounts)
	var opErr error
	go func() {
		defer close(accountsProgress)
		opErr = run(accountsProgress)
	}()

	var accountErr error
	for dp := range accountsProgress {
		if pa := dp.Accounts[accountId]; pa != nil {
			accountErr = pa.Err
			progress <- pa.ProgressAccount
		}
	}

	return errors.Join(opErr, accountErr)
}

func (c *Client) DeployAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccount, accountId client.AccountId) error {
	return projectSingleAccount(accountId, progress, func(p chan<- client.ProgressAccounts) error {
		return c.DeployAccounts(ctx, userRequester, p, accountId)
	})
}

func (c *Client) DeployAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccounts, accountIds ...client.AccountId) error {
	return c.runAccounts(ctx, func(con connector.Connector) connectorOperation {
		return func(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
			cache, err := con.Deploy(ctx, deployData, connectionData, userRequester, progress)
			return true, cache, err
		}
	}, "account.deploy", userRequester, progress, runtime.GOMAXPROCS(0), accountIds...)
}

func (c *Client) VerifyAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccount, accountId client.AccountId) error {
	return projectSingleAccount(accountId, progress, func(p chan<- client.ProgressAccounts) error {
		return c.VerifyAccounts(ctx, userRequester, p, accountId)
	})
}

func (c *Client) VerifyAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccounts, accountIds ...client.AccountId) error {
	return c.runAccounts(ctx, func(con connector.Connector) connectorOperation {
		return con.Verify
	}, "account.verify", userRequester, progress, runtime.GOMAXPROCS(0), accountIds...)
}

// --- Other Operations ---

func modelToClientAuditLog(auditLogModel db.AuditLogModel) client.AuditLog {
	return client.AuditLog{
		Id:        client.AuditLogId(auditLogModel.ID),
		Timestamp: auditLogModel.Timestamp,
		Action:    auditLogModel.Action,
		Details:   auditLogModel.Details,
		Metadata: client.AuditLogMetadata{
			Hostname: auditLogModel.Hostname.String,
			Hostuser: auditLogModel.Username,
			Referer:  auditLogModel.Referrer.String,
		},
	}
}

func (c *Client) ListAuditLogs(ctx context.Context, offset int, limit int) ([]client.AuditLog, error) {
	var auditLogModels []*db.AuditLogModel
	query := c.bun.NewSelect().
		Model(&auditLogModels).
		// The log is append-only, so the id is the insertion order. Timestamps
		// tie at clock resolution, and SQLite stores them as text with
		// trailing zeros trimmed, which does not sort chronologically.
		OrderExpr("id DESC")
	if offset > 0 {
		query = query.Offset(int64(offset))
	}
	if limit > 0 {
		query = query.Limit(int64(limit))
	}
	if err := query.Scan(ctx); err != nil {
		return nil, err
	}

	return slices.Map(auditLogModels, func(auditLogModel *db.AuditLogModel) client.AuditLog {
		return modelToClientAuditLog(*auditLogModel)
	}), nil
}

func (c *Client) ListConnectorKeys(ctx context.Context) ([]string, error) {
	return connector.Keys(), nil
}

func (c *Client) ConnectorSecretFields(connectorKey string) ([]client.SecretField, error) {
	con, err := connector.Resolve(connectorKey)
	if err != nil {
		return nil, err
	}

	return con.SecretFields(), nil
}

func (c *Client) DecommissionAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DecommissionProgressAccount, id client.AccountId, force bool) (err error) {
	done := logOperation(ctx, "account.decommission", "account_id", id, "force", force)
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

	// Same rule as deploy/verify: refuse to touch the target if the request
	// cannot be recorded.
	if err := c.writeAuditLog(ctx, c.bun, "account.decommission.requested", client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "force", Value: strconv.FormatBool(force)},
	}); err != nil {
		return i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	remoteErr := c.decommissionTarget(ctx, account, userRequester, progress)

	details := client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port)},
		{Key: "connector", Value: account.Connector},
		{Key: "force", Value: strconv.FormatBool(force)},
	}
	if remoteErr != nil {
		details = append(details, client.AuditLogDetail{Key: "result", Value: "error"}, client.AuditLogDetail{Key: "error", Value: remoteErr.Error()})
	} else {
		details = append(details, client.AuditLogDetail{Key: "result", Value: "success"})
	}
	if err := c.writeAuditLog(ctx, c.bun, "account.decommission", details); err != nil {
		return errors.Join(remoteErr, i18n.WrapError(err, "errors.client.audit_write_failed"))
	}

	if remoteErr != nil {
		progress <- client.ProgressAccount{Progress: 1, Status: i18n.Text("client.status.error")}
		if !force {
			return remoteErr
		}
	}

	return c.DeleteAccounts(ctx, id)
}

// decommissionTarget runs the connector's Decommission for an account and
// forwards its progress.
func (c *Client) decommissionTarget(ctx context.Context, account client.Account, userRequester connector.UserRequester, progress chan<- client.DecommissionProgressAccount) error {
	con, err := connector.Resolve(account.Connector)
	if err != nil {
		return err
	}

	rawCache, err := c.accountConnectorCache(ctx, account.Id)
	if err != nil {
		return err
	}
	cache, err := con.ParseCache(rawCache)
	if err != nil {
		return err
	}

	deployData := connector.DeployData{Secret: account.ConnectorSecret, Cache: cache, SystemKeySerial: account.Serial}

	connectorProgress := make(chan connector.Progress)
	go func() {
		defer close(connectorProgress)
		err = con.Decommission(ctx, deployData, accountConnectionData(account), userRequester, connectorProgress)
	}()
	for cp := range connectorProgress {
		progress <- cp
	}

	return err
}
