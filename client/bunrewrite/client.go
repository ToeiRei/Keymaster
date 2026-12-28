// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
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
	"github.com/uptrace/bun/dialect"

	// for now, directly import/activate connectors here
	_ "github.com/toeirei/keymaster/v2/connector/ssh"
)

type Client struct {
	config config.Config
	bun    bun.IDB
	// referer names the frontend implementation;
	// it is stamped onto every audit log entry this client writes.
	referer string
	// origin stamps every audit log entry, read once at start.
	origin auditOrigin
	// onboarding is shared with transaction-bound copies.
	onboarding *onboardingSessions
	// lock is cancelled with [db.ErrLockLost] when the database lock is lost,
	// and when it is released; shared with transaction-bound copies.
	lock context.Context
	// closeDB releases the database lock and closes the database; nil on
	// transaction-bound copies.
	closeDB func(context.Context) error
}

// *[Client] implements [client.Client]
var _ client.Client = (*Client)(nil)

// NewBunClient opens a configured client with the given audit referrer.
func NewBunClient(config config.Config, referer string) (*Client, error) {
	dbBun, lock, closeDB, err := db.Open(context.Background(), config.Database.Type, config.Database.Dsn)
	if err != nil {
		return nil, err
	}

	return &Client{config, dbBun, referer, readAuditOrigin(), newOnboardingSessions(), lock, closeDB}, nil
}

// NewDefaultBunClient opens an in-memory client with the given audit referrer.
func NewDefaultBunClient(referer string) (*Client, error) {
	return NewBunClient(config.Config{
		Database: config.ConfigDatabase{Type: "sqlite", Dsn: ":memory:"},
		Language: "de",
	}, referer)
}

func (c *Client) Close(ctx context.Context) error {
	if c.closeDB == nil {
		// transaction-scoped client: nothing to close.
		return nil
	}
	return c.closeDB(ctx)
}

func (c *Client) WithTransaction(ctx context.Context, fn func(ctx context.Context, c client.Client) error) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		return fn(ctx, c.inTx(tx))
	})
}

// inTx is c working in tx.
func (c *Client) inTx(tx bun.Tx) *Client {
	return &Client{c.config, tx, c.referer, c.origin, c.onboarding, c.lock, nil}
}

// readInTx runs fn on a consistent snapshot of the database: one
// transaction, repeatable read on the servers whose level is configurable, and
// read-only on SQLite, so it does not wait for the write lock; fn must not
// write, nothing enforces it. In a transaction already, fn runs in that one.
func (c *Client) readInTx(ctx context.Context, fn func(ctx context.Context, c *Client) error) error {
	if _, ok := c.bun.(bun.Tx); ok {
		return fn(ctx, c)
	}
	var opts *sql.TxOptions
	switch c.bun.Dialect().Name() {
	case dialect.PG, dialect.MySQL:
		opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead}
	case dialect.SQLite:
		opts = &sql.TxOptions{ReadOnly: true}
	}
	return db.TxErr(c.lock, c.bun.RunInTx(ctx, opts, func(ctx context.Context, tx bun.Tx) error {
		return fn(ctx, c.inTx(tx))
	}))
}

// runInTx runs fn in a transaction and reports a lost lock as such.
func (c *Client) runInTx(ctx context.Context, fn func(ctx context.Context, tx bun.Tx) error) error {
	return db.TxErr(c.lock, c.bun.RunInTx(ctx, nil, fn))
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

// auditTime renders an expiry for audit details in UTC, mapping the zero value
// (never expires) to "never" instead of a noisy zero timestamp. Postgres reads
// times back in the session's zone, so without UTC the log would mix zones.
func auditTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.UTC().Format(time.RFC3339)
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
// Without a host or user no entry can be written, so the change fails.
func (c *Client) newAuditLog(action string, details client.AuditLogDetails) (db.AuditLogModel, error) {
	if c.origin.err != nil {
		return db.AuditLogModel{}, c.origin.err
	}
	return db.AuditLogModel{
		Timestamp: time.Now(),
		Username:  c.origin.username,
		Hostname:  nullString(c.origin.hostname),
		Referrer:  nullString(c.referer),
		Action:    action,
		Details:   details,
	}, nil
}

// auditOrigin is the host and the OS user audit log entries are stamped with,
// or why they could not be read.
type auditOrigin struct {
	hostname, username string
	err                error
}

func readAuditOrigin() auditOrigin {
	hostname, err := os.Hostname()
	if err != nil {
		return auditOrigin{"", "", err}
	}

	osUser, err := user.Current()
	if err != nil {
		return auditOrigin{"", "", err}
	}

	username := osUser.Username
	if runtime.GOOS == "windows" {
		usernameParts := strings.Split(username, "\\")
		username = usernameParts[len(usernameParts)-1]
	}
	return auditOrigin{hostname, username, nil}
}

// --- PublicKey Management ---

func modelToClientPublicKey(publicKeyModel db.PublicKeyModel) client.PublicKey {
	publicKey := client.PublicKey{
		Id:          client.PublicKeyId(publicKeyModel.ID),
		Algorithm:   publicKeyModel.Algorithm,
		Data:        publicKeyModel.Data,
		Comment:     publicKeyModel.Comment,
		Description: publicKeyModel.Description,
	}
	if publicKeyModel.ExpiresAt.Valid {
		publicKey.ExpiresAt = publicKeyModel.ExpiresAt.Time
	}
	return publicKey
}

// publicKeys loads the keys with ids (nil = all), ordered by comment, with
// their tags.
func (c *Client) publicKeys(ctx context.Context, ids []int) ([]client.PublicKey, error) {
	if ids != nil && len(ids) == 0 {
		return []client.PublicKey{}, nil
	}
	var models []db.PublicKeyModel
	q := c.bun.NewSelect().Model(&models).OrderExpr("lower(comment), id")
	if ids != nil {
		q = q.Where("id IN (?)", bun.List(ids))
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	tags, err := tagsOf(ctx, c.bun, publicKeyTagOwner, ids)
	if err != nil {
		return nil, err
	}
	keys := make([]client.PublicKey, len(models))
	for i, m := range models {
		keys[i] = modelToClientPublicKey(m)
		keys[i].Tags = tags[m.ID]
	}
	return keys, nil
}

func (c *Client) CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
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
		ExpiresAt:   nullTime(expiresAt),
	}

	err = c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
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
			{Key: "expiresAt", Value: auditTime(expiresAt)},
		})
	})
	if err != nil {
		return client.PublicKey{}, err
	}

	return modelToClientPublicKey(publicKeyModel), nil
}

func (c *Client) GetPublicKey(ctx context.Context, id client.PublicKeyId) (client.PublicKey, error) {
	keys, err := c.publicKeys(ctx, []int{int(id)})
	if err != nil {
		return client.PublicKey{}, err
	}
	if len(keys) == 0 {
		return client.PublicKey{}, i18n.NewError("errors.client.public_key_not_found", id)
	}
	return keys[0], nil
}

func (c *Client) GetPublicKeys(ctx context.Context, ids ...client.PublicKeyId) ([]client.PublicKey, error) {
	publicKeys, err := c.publicKeys(ctx, slices.Map(ids, func(id client.PublicKeyId) int { return int(id) }))
	if err != nil {
		return nil, err
	}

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
	return c.publicKeys(ctx, nil)
}

func (c *Client) ListAccountKeys(ctx context.Context, accountId client.AccountId, expired bool) ([]client.PublicKey, error) {
	account, err := c.GetAccount(ctx, accountId)
	if err != nil {
		return nil, err
	}
	access, err := c.resolveAccess(ctx, []client.Account{account}, time.Now(), expired)
	if err != nil {
		return nil, err
	}
	return slices.Map(access[accountId], func(a client.Access) client.PublicKey { return a.PublicKey }), nil
}

func (c *Client) UpdatePublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	publicKeyModel := db.PublicKeyModel{
		ID:          int(id),
		Comment:     comment,
		Description: description,
		ExpiresAt:   nullTime(expiresAt),
	}

	err := c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		// MySQL counts only changed rows, so check the key exists first.
		if exists, err := tx.NewSelect().Model((*db.PublicKeyModel)(nil)).Where("id = ?", int(id)).Exists(ctx); err != nil {
			return err
		} else if !exists {
			return i18n.NewError("errors.client.public_key_not_found", id)
		}
		if _, err := tx.NewUpdate().
			Model(&publicKeyModel).
			Column("comment", "description", "expires_at").
			WherePK().
			Exec(ctx); err != nil {
			return err
		}

		return c.writeAuditLog(ctx, tx, "public_key.update", client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(int(id))},
			{Key: "comment", Value: comment},
			{Key: "description", Value: description},
			{Key: "expiresAt", Value: auditTime(expiresAt)},
		})
	})
	if err != nil {
		return client.PublicKey{}, err
	}

	return c.GetPublicKey(ctx, id)
}

func (c *Client) DeletePublicKeys(ctx context.Context, ids ...client.PublicKeyId) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		// the foreign keys would cascade too, but the audit entry names the rules
		rules, err := deleteRulesOf(ctx, tx, "public_key_id", ids)
		if err != nil {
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
			{Key: "rules", Value: auditIds(rules)},
		})
	})
}

// --- Account Management ---

// modelToClientAccount converts a stored account; a secret that does not
// parse leaves ConnectorSecret nil.
func modelToClientAccount(accountModel db.AccountModel) (client.Account, error) {
	conn, err := connector.Resolve(accountModel.Connector)
	if err != nil {
		return client.Account{}, err
	}

	secret, err := conn.ParseSecret(accountModel.ConnectorSecret)
	if err != nil {
		secret = nil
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
		UnusualServer:   unusualServer(conn, accountModel.ConnectorCache),
	}, nil
}

// hostDescriber returns the parsed cache if it describes targets; a broken
// cache describes nothing.
func hostDescriber(con connector.Connector, rawCache string) (connector.HostDescriber, bool) {
	parsed, err := con.ParseCache(rawCache)
	if err != nil {
		return nil, false
	}
	describer, ok := parsed.(connector.HostDescriber)
	return describer, ok
}

// unusualServer is [client.Account.UnusualServer] for a stored cache.
func unusualServer(con connector.Connector, rawCache string) string {
	if describer, ok := hostDescriber(con, rawCache); ok {
		return describer.UnusualServer()
	}
	return ""
}

// AccountHostInfo implements [client.Client].
func (c *Client) AccountHostInfo(ctx context.Context, id client.AccountId) ([]client.HostInfo, error) {
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	con, err := connector.Resolve(account.Connector)
	if err != nil {
		return nil, err
	}
	rawCache, err := c.accountConnectorCache(ctx, id)
	if err != nil {
		return nil, err
	}
	describer, ok := hostDescriber(con, rawCache)
	if !ok {
		return nil, nil
	}
	return describer.HostInfo(account.ConnectorSecret), nil
}

// ListServers implements [client.Client].
func (c *Client) ListServers(ctx context.Context) ([]client.Server, error) {
	var accounts []db.AccountModel
	err := c.bun.NewSelect().
		Model(&accounts).
		Column("id", "connector", "connector_cache").
		OrderExpr("id").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	type release struct{ name, version string }
	groups := map[release]*client.Server{}
	var order []release
	for _, a := range accounts {
		var r release
		unusual := false
		if con, err := connector.Resolve(a.Connector); err == nil {
			if describer, ok := hostDescriber(con, a.ConnectorCache); ok {
				r.name, r.version = describer.Server()
				unusual = describer.UnusualServer() != ""
			}
		}
		if r.name == "" {
			r, unusual = release{}, false
		}
		g, ok := groups[r]
		if !ok {
			g = &client.Server{r.name, r.version, unusual, nil}
			groups[r] = g
			order = append(order, r)
		}
		g.Accounts = append(g.Accounts, client.AccountId(a.ID))
	}
	servers := make([]client.Server, len(order))
	for i, r := range order {
		servers[i] = *groups[r]
	}
	sort.SliceStable(servers, func(i, j int) bool {
		a, b := servers[i], servers[j]
		if (a.Name == "") != (b.Name == "") {
			return b.Name == ""
		}
		return cmp.Or(
			cmp.Compare(len(b.Accounts), len(a.Accounts)),
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.Version, b.Version),
		) < 0
	})
	return servers, nil
}

// ListAccountHealth implements [client.Client]. The last contact is the later
// of the recorded one and the connector's last login, which older databases
// only have.
func (c *Client) ListAccountHealth(ctx context.Context) ([]client.AccountHealth, error) {
	var accounts []db.AccountModel
	if err := c.bun.NewSelect().Model(&accounts).OrderExpr("id").Scan(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	health := make([]client.AccountHealth, len(accounts))
	for i, a := range accounts {
		h := client.AccountHealth{
			Account:         client.AccountId(a.ID),
			Failures:        a.ContactFailures,
			LastContact:     a.LastContactAt.Time,
			LastFailure:     a.LastFailureAt.Time,
			FailureCategory: a.LastFailureCategory,
		}
		var found []client.Finding
		if con, err := connector.Resolve(a.Connector); err == nil {
			secret, err := con.ParseSecret(a.ConnectorSecret)
			if err != nil {
				secret = nil
			}
			if typed, ok := secret.(connector.KeyTyped); ok {
				h.SystemKeyType = typed.KeyType()
			}
			if describer, ok := hostDescriber(con, a.ConnectorCache); ok {
				h.Server, h.Version = describer.Server()
				h.Unusual = h.Server != "" && describer.UnusualServer() != ""
				if seen := describer.SeenAt(); seen.After(h.LastContact) {
					h.LastContact = seen
				}
				found = describer.Findings(secret)
			}
		}
		h.Findings = client.Findings(h, a.IsActive, a.ConnectorSecretRollback.Valid, found, now)
		health[i] = h
	}
	return health, nil
}

// checkPort refuses a port no SSH server can listen on.
func checkPort(port int) error {
	if port < 1 || port > 65535 {
		return i18n.NewError("errors.client.port_invalid", port)
	}
	return nil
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

func (c *Client) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	if err := checkPort(port); err != nil {
		return client.Account{}, err
	}
	serializedSecret, err := serializeSecret(connectorKey, connectorSecret)
	if err != nil {
		return client.Account{}, err
	}

	accountModel := db.AccountModel{
		Username:        username,
		Host:            host,
		Port:            port,
		Description:     description,
		Serial:          1,
		IsActive:        true,
		IsDirty:         true,
		Connector:       connectorKey,
		ConnectorSecret: serializedSecret,
	}

	err = c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().
			Model(&accountModel).
			Exec(ctx); db.IsUniqueViolation(err) {
			return i18n.NewError("errors.client.account_exists", client.Address(username, host, port))
		} else if err != nil {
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

	account, err := modelToClientAccount(accountModel)
	if err != nil {
		return client.Account{}, err
	}
	tags, err := tagsOf(ctx, c.bun, accountTagOwner, []int{int(id)})
	account.Tags = tags[int(id)]
	return account, err
}

// withAccountTags fills in the tags of accounts.
func (c *Client) withAccountTags(ctx context.Context, accounts []client.Account) ([]client.Account, error) {
	tags, err := tagsOf(ctx, c.bun, accountTagOwner, slices.Map(accounts, func(a client.Account) int { return int(a.Id) }))
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		accounts[i].Tags = tags[int(accounts[i].Id)]
	}
	return accounts, nil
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

	return c.withAccountTags(ctx, accounts)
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

	accounts, err := slicest.MapX(accountModels, func(accountModel *db.AccountModel) (client.Account, error) {
		return modelToClientAccount(*accountModel)
	})
	if err != nil {
		return nil, err
	}
	return c.withAccountTags(ctx, accounts)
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
	var dirty []client.Account
	err := c.readInTx(ctx, func(ctx context.Context, c *Client) error {
		var err error
		dirty, err = c.listAccountsDirty(ctx)
		return err
	})
	return dirty, err
}

func (c *Client) listAccountsDirty(ctx context.Context) ([]client.Account, error) {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}

	var ids []int
	var active []client.Account
	for _, account := range accounts {
		if account.IsActive {
			ids = append(ids, int(account.Id))
			active = append(active, account)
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

	access, err := c.resolveAccess(ctx, active, time.Now(), false)
	if err != nil {
		return nil, err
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
			AccountTags:     account.Tags,
			Records:         deployRecords(access[account.Id]),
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

func (c *Client) ListKeyAccounts(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Account, error) {
	if _, err := c.GetPublicKey(ctx, publicKeyId); err != nil {
		return nil, err
	}
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	access, err := c.resolveAccess(ctx, accounts, time.Now(), expired)
	if err != nil {
		return nil, err
	}
	return slices.Filter(accounts, func(a client.Account) bool {
		return slices.ContainsFunc(access[a.Id], func(x client.Access) bool { return x.PublicKey.Id == publicKeyId })
	}), nil
}

func (c *Client) UpdateAccount(ctx context.Context, id client.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	if err := checkPort(port); err != nil {
		return client.Account{}, err
	}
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

	err = c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		stored := db.AccountModel{ID: int(id)}
		if err := tx.NewSelect().Model(&stored).Column("serial", "connector", "connector_secret").WherePK().Scan(ctx); err != nil {
			return err
		}
		accountModel.Serial = stored.Serial
		var newSerial client.AuditLogDetails
		if replacesKey(stored, accountModel) {
			accountModel.Serial++
			newSerial = client.AuditLogDetails{{Key: "serial", Value: strconv.Itoa(accountModel.Serial)}}
		}

		// update account
		if _, err := tx.NewUpdate().
			Model(&accountModel).
			Column("username", "host", "port", "description", "serial", "connector", "connector_secret").
			WherePK().
			Exec(ctx); db.IsUniqueViolation(err) {
			return i18n.NewError("errors.client.account_exists", client.Address(username, host, port))
		} else if err != nil {
			return err
		}

		if err := tx.NewSelect().
			Model(&accountModel).
			WherePK().
			Scan(ctx); err != nil {
			return err
		}

		return c.writeAuditLog(ctx, tx, "account.update", append(client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(int(id))},
			{Key: "username", Value: username},
			{Key: "host", Value: host},
			{Key: "port", Value: strconv.Itoa(port)},
			{Key: "description", Value: description},
			{Key: "connector", Value: connectorKey},
			{Key: "connectorSecret", Value: auditSecret(connectorSecret)},
		}, newSerial...))
	})
	if err != nil {
		return client.Account{}, err
	}

	return c.GetAccount(ctx, id)
}

// replacesKey reports whether updated holds another system key than stored.
func replacesKey(stored, updated db.AccountModel) bool {
	if stored.Connector != updated.Connector {
		return true
	}
	con, err := connector.Resolve(updated.Connector)
	if err != nil {
		return false
	}
	now, err := con.ParseSecret(updated.ConnectorSecret)
	if err != nil {
		return false
	}
	keyed, ok := now.(connector.KeyCompared)
	if !ok {
		return false
	}
	before, err := con.ParseSecret(stored.ConnectorSecret)
	return err != nil || !keyed.SameKey(before)
}

func (c *Client) SetAccountActive(ctx context.Context, id client.AccountId, active bool) (client.Account, error) {
	accountModel := db.AccountModel{ID: int(id)}

	err := c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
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

	return c.GetAccount(ctx, id)
}

func (c *Client) DeleteAccounts(ctx context.Context, ids ...client.AccountId) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		// the foreign keys would cascade too, but the audit entry names the rules
		rules, err := deleteRulesOf(ctx, tx, "account_id", ids)
		if err != nil {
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
			{Key: "rules", Value: auditIds(rules)},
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

// accountSecret returns the account's connector secret, or why it does not parse.
func (c *Client) accountSecret(ctx context.Context, con connector.Connector, account client.Account) (connector.Secret, error) {
	if account.ConnectorSecret != nil {
		return account.ConnectorSecret, nil
	}
	var rawSecret string
	err := c.bun.NewSelect().
		Model((*db.AccountModel)(nil)).
		Column("connector_secret").
		Where("id = ?", int(account.Id)).
		Scan(ctx, &rawSecret)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, i18n.NewError("errors.client.account_not_found", account.Id)
	}
	if err != nil {
		return nil, err
	}
	return con.ParseSecret(rawSecret)
}

func (c *Client) accountDeployData(ctx context.Context, con connector.Connector, account client.Account) (connector.DeployData, error) {
	secret, err := c.accountSecret(ctx, con, account)
	if err != nil {
		return connector.DeployData{}, err
	}

	rawCache, err := c.accountConnectorCache(ctx, account.Id)
	if err != nil {
		return connector.DeployData{}, err
	}

	cache, err := con.ParseCache(rawCache)
	if err != nil {
		return connector.DeployData{}, err
	}

	// The caller's account may be stale; its tags decide which rules apply.
	var access map[client.AccountId][]client.Access
	err = c.readInTx(ctx, func(ctx context.Context, c *Client) error {
		tags, err := tagsOf(ctx, c.bun, accountTagOwner, []int{int(account.Id)})
		if err != nil {
			return err
		}
		account.Tags = tags[int(account.Id)]
		access, err = c.resolveAccess(ctx, []client.Account{account}, time.Now(), false)
		return err
	})
	if err != nil {
		return connector.DeployData{}, err
	}

	return connector.DeployData{
		AccountTags:     account.Tags,
		Records:         deployRecords(access[account.Id]),
		Secret:          secret,
		Cache:           cache,
		SystemKeySerial: account.Serial,
	}, nil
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
func (c *Client) runAccounts(ctx context.Context, selectOp func(connector.Connector) connectorOperation, action string, userRequester connector.UserRequester, progress chan<- client.ProgressAccounts, concurrent int, accountIds ...client.AccountId) error {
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
		progress <- client.ProgressAccounts{Accounts: progressMap}.Clone()
	}
	return nil
}

// runAccount performs the connector operation for a single account, streaming
// its progress into the shared aggregate. Any failure to reach the connector is
// reported as an error status on that account rather than aborting the batch.
// Once the operation resolves, its outcome is recorded under action. The remote
// side effect has already happened by then, so a failed audit write cannot be
// rolled back: it is surfaced as an error on this account's progress instead.
func (c *Client) runAccount(ctx context.Context, account client.Account, selectOp func(connector.Connector) connectorOperation, action string, progressChanAccount chan accountProgressUpdate, userRequester connector.UserRequester) {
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
		c.recordContact(ctx, account.Id, err)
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
		sendProgress(client.ProgressAccountWithError{
			Progress: 1,
			Status:   i18n.Text("client.status.error"),
			Err:      errors.Join(opErr, i18n.WrapError(auditErr, "errors.client.audit_write_failed")),
		})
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

func (c *Client) ListAuditLogs(ctx context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
	var auditLogModels []*db.AuditLogModel
	query := c.bun.NewSelect().
		Model(&auditLogModels).
		// The log is append-only, so the id is the insertion order. Timestamps
		// tie at clock resolution, and SQLite stores them as text with
		// trailing zeros trimmed, which does not sort chronologically.
		OrderExpr("id DESC")
	if after > 0 {
		query = query.Where("id < ?", after)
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

func (c *Client) DecommissionAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DecommissionProgressAccount, id client.AccountId, force bool) error {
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

	secret, err := c.accountSecret(ctx, con, account)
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

	tags, err := tagsOf(ctx, c.bun, accountTagOwner, []int{int(account.Id)})
	if err != nil {
		return err
	}
	deployData := connector.DeployData{AccountTags: tags[int(account.Id)], Secret: secret, Cache: cache, SystemKeySerial: account.Serial}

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
