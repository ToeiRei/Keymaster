// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package core is Keymaster's business logic: it implements [api.Service] on a
// database, reaches hosts through the connectors and writes the audit log.
package core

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
	stdslices "slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/bobg/go-generics/v4/slices"
	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/slicest"
	"github.com/toeirei/keymaster/v2/util/sshkey"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"

	// for now, directly import/activate connectors here
	_ "github.com/toeirei/keymaster/v2/connector/ssh"
)

// Core implements [api.Service]; one Core at a time can use a database.
type Core struct {
	// leases need callers told apart, see package guard
	api.NoLeases
	config config.Config
	bun    bun.IDB
	// referer names the frontend implementation; it is stamped onto every
	// audit log entry, unless the call's actor names another.
	referer string
	// origin stamps the audit log entries of calls without an actor, read once
	// at start.
	origin auditOrigin
	// onboarding is shared with transaction-bound copies.
	onboarding *onboardingSessions
	// lock is cancelled with [db.ErrLockLost] when the database lock is lost,
	// and when it is released; shared with transaction-bound copies.
	lock context.Context
	// changes is shared with transaction-bound copies.
	changes *changeKeeper
	// closeDB releases the database lock and closes the database; nil on
	// transaction-bound copies.
	closeDB func(context.Context) error
}

// *[Core] implements [api.Service]
var _ api.Service = (*Core)(nil)

// Open opens the core on the configured database, with the given audit referrer.
func Open(config config.Config, referer string) (*Core, error) {
	dbBun, lock, closeDB, err := db.Open(context.Background(), config.Database.Type, config.Database.Dsn)
	if err != nil {
		return nil, err
	}

	c := &Core{api.NoLeases{}, config, dbBun, referer, readAuditOrigin(), newOnboardingSessions(), lock, newChangeKeeper(config.Server.KeepChangesDays), closeDB}
	if err := c.changes.prune(context.Background(), dbBun); err != nil {
		return nil, errors.Join(err, closeDB(context.Background()))
	}
	return c, nil
}

// OpenMemory opens the core on an in-memory database, with the given audit referrer.
func OpenMemory(referer string) (*Core, error) {
	return Open(config.Config{
		Database: config.ConfigDatabase{Type: "sqlite", Dsn: ":memory:"},
		Language: "de",
	}, referer)
}

// Done is closed when the core lost its database to another instance, and when
// it is closed: from then on every call fails.
func (c *Core) Done() <-chan struct{} { return c.lock.Done() }

func (c *Core) Close(ctx context.Context) error {
	if c.closeDB == nil {
		// transaction-scoped: nothing to close.
		return nil
	}
	return c.closeDB(ctx)
}

// WithTransaction runs fn on a service bound to one transaction. It is not
// part of [api.Service]: a client must not hold a transaction open.
func (c *Core) WithTransaction(ctx context.Context, fn func(ctx context.Context, c api.Service) error) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		return fn(ctx, c.inTx(tx))
	})
}

// inTx is c working in tx.
func (c *Core) inTx(tx bun.Tx) *Core {
	return &Core{api.NoLeases{}, c.config, tx, c.referer, c.origin, c.onboarding, c.lock, c.changes, nil}
}

// readInTx runs fn on a consistent snapshot of the database: one
// transaction, repeatable read on the servers whose level is configurable, and
// read-only on SQLite, so it does not wait for the write lock; fn must not
// write, nothing enforces it. In a transaction already, fn runs in that one.
func (c *Core) readInTx(ctx context.Context, fn func(ctx context.Context, c *Core) error) error {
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
func (c *Core) runInTx(ctx context.Context, fn func(ctx context.Context, tx bun.Tx) error) error {
	return db.TxErr(c.lock, c.bun.RunInTx(ctx, nil, fn))
}

// --- Helper functions ---

// nullTime converts a time.Time into a sql.NullTime, treating the zero value as
// NULL (i.e. "never expires"). It drops fractions of a second, which MySQL
// cannot keep: a rollback has to find the same time after a move there.
func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t.Truncate(time.Second), Valid: !t.IsZero()}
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

// intIds are ids as the database has them.
func intIds[T ~int](ids []T) []int {
	ints := make([]int, len(ids))
	for i, id := range ids {
		ints[i] = int(id)
	}
	return ints
}

// unique are ids without repetitions, in their order.
func unique[T comparable](ids []T) []T {
	seen := make(map[T]bool, len(ids))
	return stdslices.DeleteFunc(stdslices.Clone(ids), func(id T) bool {
		known := seen[id]
		seen[id] = true
		return known
	})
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
func accountOpAuditDetails(account api.Account, keyCount int, opErr error) api.AuditLogDetails {
	details := api.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(account.Id))},
		{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port)},
		{Key: "connector", Value: account.Connector},
	}
	if opErr != nil {
		return append(details,
			api.AuditLogDetail{Key: "result", Value: "error"},
			api.AuditLogDetail{Key: "error", Value: opErr.Error()},
		)
	}
	return append(details,
		api.AuditLogDetail{Key: "result", Value: "success"},
		api.AuditLogDetail{Key: "keyCount", Value: strconv.Itoa(keyCount)},
	)
}

// writeAuditLog records a single audit log entry through the given handle.
// Callers pass the transaction (tx) from their surrounding RunInTx so the audit
// entry is committed (or rolled back) atomically with the change it documents.
func (c *Core) writeAuditLog(ctx context.Context, idb bun.IDB, action string, details api.AuditLogDetails) error {
	auditLogModel, err := c.newAuditLog(ctx, action, details)
	if err != nil {
		return err
	}
	_, err = idb.NewInsert().
		Model(&auditLogModel).
		Exec(ctx)
	return err
}

// newAuditLog builds an audit log entry stamped with now and the actor of ctx,
// else this host and user. Without a user no entry can be written, so the
// change fails.
func (c *Core) newAuditLog(ctx context.Context, action string, details api.AuditLogDetails) (db.AuditLogModel, error) {
	actor, ok := api.ActorOf(ctx)
	switch {
	case !ok && c.origin.err != nil:
		return db.AuditLogModel{}, c.origin.err
	case !ok:
		actor = api.Actor{User: c.origin.username, Host: c.origin.hostname}
	case actor.User == "":
		return db.AuditLogModel{}, errors.New("the caller has no name for the audit log")
	}
	if actor.Trusted {
		details = append(stdslices.Clone(details), api.AuditLogDetail{Key: "secondFactor", Value: "trusted network"})
	}
	return db.AuditLogModel{
		Timestamp: time.Now(),
		Username:  actor.User,
		Hostname:  nullString(actor.Host),
		Referrer:  nullString(cmp.Or(actor.Referer, c.referer)),
		Action:    action,
		Details:   details,
		DeviceId:  sql.NullInt64{Int64: int64(actor.Device), Valid: actor.Device != 0},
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

func modelToClientPublicKey(publicKeyModel db.PublicKeyModel) api.PublicKey {
	publicKey := api.PublicKey{
		Id:          api.PublicKeyId(publicKeyModel.ID),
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
func (c *Core) publicKeys(ctx context.Context, ids []int) ([]api.PublicKey, error) {
	if ids != nil && len(ids) == 0 {
		return []api.PublicKey{}, nil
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
	keys := make([]api.PublicKey, len(models))
	for i, m := range models {
		keys[i] = modelToClientPublicKey(m)
		keys[i].Tags = tags[m.ID]
	}
	return keys, nil
}

func (c *Core) CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (api.PublicKey, error) {
	// Parse the key to extract algorithm and key data.
	alg, data, _, _, err := sshkey.Parse(key)
	if err != nil {
		return api.PublicKey{}, err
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
		return c.writeChange(ctx, tx, "public_key.create", api.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(publicKeyModel.ID)},
			{Key: "algorithm", Value: alg},
			{Key: "data", Value: data},
			{Key: "comment", Value: comment},
			{Key: "description", Value: description},
			{Key: "expiresAt", Value: auditTime(expiresAt)},
		}, watch{touched: touched{keys: []int{publicKeyModel.ID}}})
	})
	if err != nil {
		return api.PublicKey{}, err
	}

	return modelToClientPublicKey(publicKeyModel), nil
}

func (c *Core) GetPublicKey(ctx context.Context, id api.PublicKeyId) (api.PublicKey, error) {
	keys, err := c.publicKeys(ctx, []int{int(id)})
	if err != nil {
		return api.PublicKey{}, err
	}
	if len(keys) == 0 {
		return api.PublicKey{}, i18n.NewError("errors.client.public_key_not_found", id)
	}
	return keys[0], nil
}

func (c *Core) GetPublicKeys(ctx context.Context, ids ...api.PublicKeyId) ([]api.PublicKey, error) {
	ids = unique(ids)
	publicKeys, err := c.publicKeys(ctx, slices.Map(ids, func(id api.PublicKeyId) int { return int(id) }))
	if err != nil {
		return nil, err
	}

	if len(publicKeys) != len(ids) {
		publicKeyIds := slices.Map(publicKeys, func(publicKey api.PublicKey) api.PublicKeyId { return publicKey.Id })
		missingIds := slices.Map(slices.Filter(ids, func(id api.PublicKeyId) bool {
			return !slices.Contains(publicKeyIds, id)
		}), func(id api.PublicKeyId) string { return fmt.Sprint(id) })
		return nil, i18n.NewError("errors.client.public_keys_not_found", strings.Join(missingIds, ", "))
	}

	return publicKeys, nil
}

func (c *Core) ListPublicKeys(ctx context.Context) ([]api.PublicKey, error) {
	return c.publicKeys(ctx, nil)
}

func (c *Core) ListAccountKeys(ctx context.Context, accountId api.AccountId, expired bool) ([]api.PublicKey, error) {
	account, err := c.GetAccount(ctx, accountId)
	if err != nil {
		return nil, err
	}
	access, err := c.resolveAccess(ctx, []api.Account{account}, time.Now(), expired)
	if err != nil {
		return nil, err
	}
	return slices.Map(access[accountId], func(a api.Access) api.PublicKey { return a.PublicKey }), nil
}

func (c *Core) UpdatePublicKey(ctx context.Context, id api.PublicKeyId, comment string, description string, expiresAt time.Time) (api.PublicKey, error) {
	publicKeyModel := db.PublicKeyModel{
		ID:          int(id),
		Comment:     comment,
		Description: description,
		ExpiresAt:   nullTime(expiresAt),
	}

	var key api.PublicKey
	err := c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		// MySQL counts only changed rows, so check the key exists first.
		if exists, err := tx.NewSelect().Model((*db.PublicKeyModel)(nil)).Where("id = ?", int(id)).Exists(ctx); err != nil {
			return err
		} else if !exists {
			return i18n.NewError("errors.client.public_key_not_found", id)
		}
		watched, err := newWatch(ctx, tx, touched{keys: []int{int(id)}})
		if err != nil {
			return err
		}
		if _, err := tx.NewUpdate().
			Model(&publicKeyModel).
			Column("comment", "description", "expires_at").
			WherePK().
			Exec(ctx); err != nil {
			return err
		}

		if err := c.writeChange(ctx, tx, "public_key.update", api.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(int(id))},
			{Key: "comment", Value: comment},
			{Key: "description", Value: description},
			{Key: "expiresAt", Value: auditTime(expiresAt)},
		}, watched); err != nil {
			return err
		}
		key, err = c.inTx(tx).GetPublicKey(ctx, id)
		return err
	})
	if err != nil {
		return api.PublicKey{}, err
	}
	return key, nil
}

func (c *Core) DeletePublicKeys(ctx context.Context, ids ...api.PublicKeyId) error {
	if ids = unique(ids); len(ids) == 0 {
		return nil
	}
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		watched, err := newWatch(ctx, tx, touched{keys: intIds(ids), keyTags: intIds(ids), keyRules: intIds(ids)})
		if err != nil {
			return err
		}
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

		return c.writeChange(ctx, tx, "public_key.delete", api.AuditLogDetails{
			{Key: "ids", Value: auditIds(ids)},
			{Key: "rules", Value: auditIds(rules)},
		}, watched)
	})
}

// --- Account Management ---

// modelToClientAccount converts a stored account, leaving its credentials
// out; a secret that does not parse leaves ConnectorSecret nil.
func modelToClientAccount(accountModel db.AccountModel) (api.Account, error) {
	conn, err := connector.Resolve(accountModel.Connector)
	if err != nil {
		return api.Account{}, err
	}

	secret, err := conn.ParseSecret(accountModel.ConnectorSecret)
	if err != nil {
		secret = nil
	}

	return api.Account{
		Id:              api.AccountId(accountModel.ID),
		Username:        accountModel.Username,
		Host:            accountModel.Host,
		Port:            accountModel.Port,
		Description:     accountModel.Description,
		Serial:          accountModel.Serial,
		Connector:       accountModel.Connector,
		ConnectorSecret: connector.StoredFields(secret),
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

// unusualServer is [api.Account.UnusualServer] for a stored cache.
func unusualServer(con connector.Connector, rawCache string) string {
	if describer, ok := hostDescriber(con, rawCache); ok {
		return describer.UnusualServer()
	}
	return ""
}

// AccountHostInfo implements [api.Service].
func (c *Core) AccountHostInfo(ctx context.Context, id api.AccountId) ([]api.HostInfo, error) {
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	con, err := connector.Resolve(account.Connector)
	if err != nil {
		return nil, err
	}
	stored, err := c.accountConnectorState(ctx, id)
	if err != nil {
		return nil, err
	}
	describer, ok := hostDescriber(con, stored.ConnectorCache)
	if !ok {
		return nil, nil
	}
	secret, err := con.ParseSecret(stored.ConnectorSecret)
	if err != nil {
		secret = nil
	}
	return describer.HostInfo(secret), nil
}

// ListServers implements [api.Service].
func (c *Core) ListServers(ctx context.Context) ([]api.Server, error) {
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
	groups := map[release]*api.Server{}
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
			g = &api.Server{r.name, r.version, unusual, nil}
			groups[r] = g
			order = append(order, r)
		}
		g.Accounts = append(g.Accounts, api.AccountId(a.ID))
	}
	servers := make([]api.Server, len(order))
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

// ListAccountHealth implements [api.Service]. The last contact is the later
// of the recorded one and the connector's last login, which older databases
// only have.
func (c *Core) ListAccountHealth(ctx context.Context) ([]api.AccountHealth, error) {
	var accounts []db.AccountModel
	if err := c.bun.NewSelect().Model(&accounts).OrderExpr("id").Scan(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	health := make([]api.AccountHealth, len(accounts))
	for i, a := range accounts {
		h := api.AccountHealth{
			Account:         api.AccountId(a.ID),
			Failures:        a.ContactFailures,
			LastContact:     a.LastContactAt.Time,
			LastFailure:     a.LastFailureAt.Time,
			FailureCategory: a.LastFailureCategory,
		}
		var found []api.Finding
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
		h.Findings = api.Findings(h, a.IsActive, a.ConnectorSecretRollback.Valid, found, now)
		health[i] = h
	}
	return health, nil
}

// checkAddress returns host as accounts store it, and refuses what no account
// can have: a missing or endless user or host, or a port no SSH server can
// listen on.
func checkAddress(username, host string, port int) (string, error) {
	host = plainHost(host)
	for _, part := range []string{username, host} {
		if strings.TrimSpace(part) == "" || utf8.RuneCountInString(part) > 255 {
			return "", i18n.NewError("errors.client.address_invalid")
		}
	}
	if strings.ContainsAny(host, "[]") {
		return "", i18n.NewError("errors.ssh.no_host", host)
	}
	return host, checkPort(port)
}

// plainHost is host without spaces around it and the brackets of an IPv6
// address, so that one host cannot have two accounts for the same user.
func plainHost(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = strings.TrimSpace(host[1 : len(host)-1])
	}
	return host
}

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

func (c *Core) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (api.Account, error) {
	host, err := checkAddress(username, host, port)
	if err != nil {
		return api.Account{}, err
	}
	serializedSecret, err := serializeSecret(connectorKey, connectorSecret)
	if err != nil {
		return api.Account{}, err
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
			return i18n.NewError("errors.client.account_exists", api.Address(username, host, port))
		} else if err != nil {
			return err
		}
		return c.writeChange(ctx, tx, "account.create", api.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(accountModel.ID)},
			{Key: "username", Value: username},
			{Key: "host", Value: host},
			{Key: "port", Value: strconv.Itoa(port)},
			{Key: "description", Value: description},
			{Key: "connector", Value: connectorKey},
			{Key: "connectorSecret", Value: auditSecret(connectorSecret)},
		}, watch{touched: touched{accounts: []int{accountModel.ID}}})
	})
	if err != nil {
		return api.Account{}, err
	}

	return modelToClientAccount(accountModel)
}

func (c *Core) GetAccount(ctx context.Context, id api.AccountId) (api.Account, error) {
	accountModel := db.AccountModel{ID: int(id)}
	err := c.bun.NewSelect().
		Model(&accountModel).
		WherePK().
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return api.Account{}, i18n.NewError("errors.client.account_not_found", id)
	}
	if err != nil {
		return api.Account{}, err
	}

	account, err := modelToClientAccount(accountModel)
	if err != nil {
		return api.Account{}, err
	}
	tags, err := tagsOf(ctx, c.bun, accountTagOwner, []int{int(id)})
	account.Tags = tags[int(id)]
	return account, err
}

// withAccountTags fills in the tags of accounts.
func (c *Core) withAccountTags(ctx context.Context, accounts []api.Account) ([]api.Account, error) {
	tags, err := tagsOf(ctx, c.bun, accountTagOwner, slices.Map(accounts, func(a api.Account) int { return int(a.Id) }))
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		accounts[i].Tags = tags[int(accounts[i].Id)]
	}
	return accounts, nil
}

func (c *Core) GetAccounts(ctx context.Context, ids ...api.AccountId) ([]api.Account, error) {
	ids = unique(ids)
	var accountModels []*db.AccountModel
	err := c.bun.NewSelect().
		Model(&accountModels).
		Where("id IN (?)", bun.List(ids)).
		Scan(ctx)
	if err != nil {
		return nil, err
	}

	accounts, err := slicest.MapX(accountModels, func(accountModel *db.AccountModel) (api.Account, error) {
		return modelToClientAccount(*accountModel)
	})
	if err != nil {
		return nil, err
	}

	if len(accounts) != len(ids) {
		accountIds := slices.Map(accounts, func(account api.Account) api.AccountId { return account.Id })
		missingIds := slices.Map(slices.Filter(ids, func(id api.AccountId) bool {
			return !slices.Contains(accountIds, id)
		}), func(id api.AccountId) string { return fmt.Sprint(id) })
		return nil, i18n.NewError("errors.client.accounts_not_found", strings.Join(missingIds, ", "))
	}

	return c.withAccountTags(ctx, accounts)
}

func (c *Core) ListAccounts(ctx context.Context) ([]api.Account, error) {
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

	accounts, err := slicest.MapX(accountModels, func(accountModel *db.AccountModel) (api.Account, error) {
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

func (c *Core) ListAccountsDirty(ctx context.Context) ([]api.Account, error) {
	var dirty []api.Account
	err := c.readInTx(ctx, func(ctx context.Context, c *Core) error {
		var err error
		dirty, err = c.listAccountsDirty(ctx)
		return err
	})
	return dirty, err
}

func (c *Core) listAccountsDirty(ctx context.Context) ([]api.Account, error) {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}

	var ids []int
	var active []api.Account
	for _, account := range accounts {
		if account.IsActive {
			ids = append(ids, int(account.Id))
			active = append(active, account)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	var models []db.AccountModel
	if err := c.bun.NewSelect().Model(&models).
		Column("id", "connector_cache", "connector_secret").Where("id IN (?)", bun.List(ids)).Scan(ctx); err != nil {
		return nil, err
	}
	stored := make(map[int]db.AccountModel, len(models))
	for _, model := range models {
		stored[model.ID] = model
	}

	access, err := c.resolveAccess(ctx, active, time.Now(), false)
	if err != nil {
		return nil, err
	}

	var dirty []api.Account
	for _, account := range accounts {
		if !account.IsActive {
			continue
		}
		state, found := stored[int(account.Id)]
		con, resolveErr := connector.Resolve(account.Connector)
		if !found || resolveErr != nil {
			dirty = append(dirty, account)
			continue
		}
		cache, cacheErr := con.ParseCache(state.ConnectorCache)
		if cacheErr != nil {
			dirty = append(dirty, account)
			continue
		}
		secret, secretErr := con.ParseSecret(state.ConnectorSecret)
		if secretErr != nil {
			secret = nil
		}
		data := connector.DeployData{
			AccountTags:     account.Tags,
			Records:         deployRecords(access[account.Id]),
			Secret:          secret,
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

func (c *Core) ListKeyAccounts(ctx context.Context, publicKeyId api.PublicKeyId, expired bool) ([]api.Account, error) {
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
	return slices.Filter(accounts, func(a api.Account) bool {
		return slices.ContainsFunc(access[a.Id], func(x api.Access) bool { return x.PublicKey.Id == publicKeyId })
	}), nil
}

func (c *Core) UpdateAccount(ctx context.Context, id api.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (api.Account, error) {
	host, err := checkAddress(username, host, port)
	if err != nil {
		return api.Account{}, err
	}
	serializedSecret, err := serializeSecret(connectorKey, connectorSecret)
	if err != nil {
		return api.Account{}, err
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

	var account api.Account
	err = c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		watched, err := newWatch(ctx, tx, touched{accounts: []int{int(id)}})
		if err != nil {
			return err
		}
		stored := db.AccountModel{ID: int(id)}
		if err := tx.NewSelect().Model(&stored).Column("serial", "connector", "connector_secret").WherePK().Scan(ctx); errors.Is(err, sql.ErrNoRows) {
			return i18n.NewError("errors.client.account_not_found", id)
		} else if err != nil {
			return err
		}
		accountModel.Serial = stored.Serial
		var newSerial api.AuditLogDetails
		if replacesKey(stored, accountModel) {
			accountModel.Serial++
			newSerial = api.AuditLogDetails{{Key: "serial", Value: strconv.Itoa(accountModel.Serial)}}
		}

		// update account
		if _, err := tx.NewUpdate().
			Model(&accountModel).
			Column("username", "host", "port", "description", "serial", "connector", "connector_secret").
			WherePK().
			Exec(ctx); db.IsUniqueViolation(err) {
			return i18n.NewError("errors.client.account_exists", api.Address(username, host, port))
		} else if err != nil {
			return err
		}

		if err := c.writeChange(ctx, tx, "account.update", append(api.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(int(id))},
			{Key: "username", Value: username},
			{Key: "host", Value: host},
			{Key: "port", Value: strconv.Itoa(port)},
			{Key: "description", Value: description},
			{Key: "connector", Value: connectorKey},
			{Key: "connectorSecret", Value: auditSecret(connectorSecret)},
		}, newSerial...), watched); err != nil {
			return err
		}
		account, err = c.inTx(tx).GetAccount(ctx, id)
		return err
	})
	if err != nil {
		return api.Account{}, err
	}
	return account, nil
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

func (c *Core) SetAccountActive(ctx context.Context, id api.AccountId, active bool) (api.Account, error) {
	var account api.Account
	err := c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		// MySQL counts only changed rows, so check the account exists first.
		if exists, err := tx.NewSelect().Model((*db.AccountModel)(nil)).Where("id = ?", int(id)).Exists(ctx); err != nil {
			return err
		} else if !exists {
			return i18n.NewError("errors.client.account_not_found", id)
		}
		watched, err := newWatch(ctx, tx, touched{accounts: []int{int(id)}})
		if err != nil {
			return err
		}
		if _, err := tx.NewUpdate().
			Model((*db.AccountModel)(nil)).
			Set("is_active = ?", active).
			Where("id = ?", int(id)).
			Exec(ctx); err != nil {
			return err
		}
		if err := c.writeChange(ctx, tx, "account.set_active", api.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(int(id))},
			{Key: "active", Value: strconv.FormatBool(active)},
		}, watched); err != nil {
			return err
		}
		account, err = c.inTx(tx).GetAccount(ctx, id)
		return err
	})
	if err != nil {
		return api.Account{}, err
	}
	return account, nil
}

func (c *Core) DeleteAccounts(ctx context.Context, ids ...api.AccountId) error {
	return c.deleteAccounts(ctx, false, ids...)
}

// deleteAccounts deletes accounts; onHost if their hosts were cleaned up, so
// that bringing the accounts back would not help.
func (c *Core) deleteAccounts(ctx context.Context, onHost bool, ids ...api.AccountId) error {
	if ids = unique(ids); len(ids) == 0 {
		return nil
	}
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		watched, err := newWatch(ctx, tx, touched{accounts: intIds(ids), accountTags: intIds(ids), accountRules: intIds(ids)})
		if err != nil {
			return err
		}
		watched.onHost = onHost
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

		return c.writeChange(ctx, tx, "account.delete", api.AuditLogDetails{
			{Key: "ids", Value: auditIds(ids)},
			{Key: "rules", Value: auditIds(rules)},
		}, watched)
	})
}

// IsAccountDirty implements [api.Service].
func (c *Core) IsAccountDirty(ctx context.Context, id api.AccountId) (bool, error) {
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return true, err
	}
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

// accountConnectorState reads what the account's connector stored: its secret
// and its cache, which [api.Account] does not carry.
func (c *Core) accountConnectorState(ctx context.Context, id api.AccountId) (db.AccountModel, error) {
	model := db.AccountModel{ID: int(id)}
	err := c.bun.NewSelect().
		Model(&model).
		Column("connector_secret", "connector_cache").
		WherePK().
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return model, i18n.NewError("errors.client.account_not_found", id)
	}
	return model, err
}

// accountSecretAndCache returns the account's parsed secret and cache, or why
// one does not parse.
func (c *Core) accountSecretAndCache(ctx context.Context, con connector.Connector, id api.AccountId) (connector.Secret, connector.Cache, error) {
	stored, err := c.accountConnectorState(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	secret, err := con.ParseSecret(stored.ConnectorSecret)
	if err != nil {
		return nil, nil, err
	}
	cache, err := con.ParseCache(stored.ConnectorCache)
	return secret, cache, err
}

func (c *Core) accountDeployData(ctx context.Context, con connector.Connector, account api.Account) (connector.DeployData, error) {
	secret, cache, err := c.accountSecretAndCache(ctx, con, account.Id)
	if err != nil {
		return connector.DeployData{}, err
	}

	// The caller's account may be stale; its tags decide which rules apply.
	var access map[api.AccountId][]api.Access
	err = c.readInTx(ctx, func(ctx context.Context, c *Core) error {
		tags, err := tagsOf(ctx, c.bun, accountTagOwner, []int{int(account.Id)})
		if err != nil {
			return err
		}
		account.Tags = tags[int(account.Id)]
		access, err = c.resolveAccess(ctx, []api.Account{account}, time.Now(), false)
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
		SaveConfirmedCache: func(ctx context.Context, cache connector.Cache) error {
			if err := c.storeConnectorState(ctx, account.Id, nil, 0, cache); err != nil {
				return fmt.Errorf("save confirmed connector cache: %w", err)
			}
			return nil
		},
	}, nil
}

func accountConnectionData(account api.Account) connector.ConnectionData {
	return connector.ConnectionData{
		User: account.Username,
		Host: account.Host,
		Port: account.Port,
	}
}

type connectorOperation func(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (ok bool, newCache connector.Cache, err error)

type accountProgressUpdate struct {
	accountId api.AccountId
	progress  api.ProgressAccountWithError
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
func (c *Core) runAccounts(ctx context.Context, selectOp func(connector.Connector) connectorOperation, action string, userRequester connector.UserRequester, progress chan<- api.ProgressAccounts, concurrent int, accountIds ...api.AccountId) error {
	if accountIds = unique(accountIds); len(accountIds) == 0 {
		return nil
	}
	accounts, err := c.GetAccounts(ctx, accountIds...)
	if err != nil {
		return err
	}

	// Record the request up front. If we cannot even record that the operation was requested, refuse to run it
	if err := c.writeAuditLog(ctx, c.bun, action+".requested", api.AuditLogDetails{
		{Key: "accountIds", Value: auditIds(accountIds)},
	}); err != nil {
		return i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	if concurrent <= 0 {
		concurrent = len(accountIds)
	}
	semaphore := make(chan struct{}, concurrent)

	progressMap := slicest.ToMap(accounts, func(account api.Account) (api.AccountId, *api.ProgressAccountWithError) {
		return account.Id, &api.ProgressAccountWithError{Progress: 0, Status: i18n.Text("client.status.not_started")}
	})

	accountProgressChan := make(chan accountProgressUpdate, concurrent)

	var wg sync.WaitGroup
	for _, account := range accounts {
		wg.Add(1)
		go func(account api.Account) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
			case <-ctx.Done():
				accountProgressChan <- accountProgressUpdate{account.Id, api.ProgressAccountWithError{
					ProgressAccount: api.ProgressAccount{Progress: 1, Status: i18n.Text("client.status.canceled")},
					Err:             ctx.Err(),
				}}
				return
			}
			defer func() { <-semaphore }()

			if err := ctx.Err(); err != nil {
				accountProgressChan <- accountProgressUpdate{account.Id, api.ProgressAccountWithError{
					ProgressAccount: api.ProgressAccount{Progress: 1, Status: i18n.Text("client.status.canceled")},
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
		progress <- api.ProgressAccounts{Accounts: progressMap}.Clone()
	}
	return nil
}

// runAccount performs the connector operation for a single account, streaming
// its progress into the shared aggregate. Any failure to reach the connector is
// reported as an error status on that account rather than aborting the batch.
// Once the operation resolves, its outcome is recorded under action. The remote
// side effect has already happened by then, so a failed audit write cannot be
// rolled back: it is surfaced as an error on this account's progress instead.
func (c *Core) runAccount(ctx context.Context, account api.Account, selectOp func(connector.Connector) connectorOperation, action string, progressChanAccount chan accountProgressUpdate, userRequester connector.UserRequester) {
	sendProgress := func(progress api.ProgressAccountWithError) {
		progressChanAccount <- accountProgressUpdate{
			account.Id,
			progress,
		}
	}

	fail := func(err error) {
		sendProgress(api.ProgressAccountWithError{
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
			sendProgress(api.ProgressAccountWithError{ProgressAccount: cp})
		}
		// what happened on the host is recorded even if cancelled by now
		ctx := context.WithoutCancel(ctx)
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

	if auditErr := c.writeAuditLog(context.WithoutCancel(ctx), c.bun, action, accountOpAuditDetails(account, keyCount, opErr)); auditErr != nil {
		sendProgress(api.ProgressAccountWithError{
			Progress: 1,
			Status:   i18n.Text("client.status.error"),
			Err:      errors.Join(opErr, i18n.WrapError(auditErr, "errors.client.audit_write_failed")),
		})
	}
}

// projectSingleAccount runs a batch operation for one account and projects the
// aggregate progress down onto that account's single-account channel, returning
// its terminal error joined with any operation-level error. The caller owns progress.
func projectSingleAccount(accountId api.AccountId, progress chan<- api.ProgressAccount, run func(chan<- api.ProgressAccounts) error) error {
	accountsProgress := make(chan api.ProgressAccounts)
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

func (c *Core) DeployAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DeployProgressAccount, accountId api.AccountId) error {
	return projectSingleAccount(accountId, progress, func(p chan<- api.ProgressAccounts) error {
		return c.DeployAccounts(ctx, userRequester, p, accountId)
	})
}

func (c *Core) DeployAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DeployProgressAccounts, accountIds ...api.AccountId) error {
	return c.runAccounts(ctx, func(con connector.Connector) connectorOperation {
		return func(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
			cache, err := con.Deploy(ctx, deployData, connectionData, userRequester, progress)
			return true, cache, err
		}
	}, "account.deploy", userRequester, progress, runtime.GOMAXPROCS(0), accountIds...)
}

func (c *Core) VerifyAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccount, accountId api.AccountId) error {
	return projectSingleAccount(accountId, progress, func(p chan<- api.ProgressAccounts) error {
		return c.VerifyAccounts(ctx, userRequester, p, accountId)
	})
}

func (c *Core) VerifyAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccounts, accountIds ...api.AccountId) error {
	return c.runAccounts(ctx, func(con connector.Connector) connectorOperation {
		return con.Verify
	}, "account.verify", userRequester, progress, runtime.GOMAXPROCS(0), accountIds...)
}

// --- Other Operations ---

func modelToClientAuditLog(auditLogModel db.AuditLogModel) api.AuditLog {
	return api.AuditLog{
		Id:        api.AuditLogId(auditLogModel.ID),
		Timestamp: auditLogModel.Timestamp,
		Action:    auditLogModel.Action,
		Details:   auditLogModel.Details,
		Metadata: api.AuditLogMetadata{
			Hostname: auditLogModel.Hostname.String,
			Hostuser: auditLogModel.Username,
			Referer:  auditLogModel.Referrer.String,
		},
	}
}

func (c *Core) ListAuditLogs(ctx context.Context, after api.AuditLogId, limit int) ([]api.AuditLog, error) {
	return c.listAuditLogs(ctx, after, limit, 0)
}

// listAuditLogs lists the entries that device wrote, or all for 0.
func (c *Core) listAuditLogs(ctx context.Context, after api.AuditLogId, limit int, device api.DeviceId) ([]api.AuditLog, error) {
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
	if device != 0 {
		query = query.Where("device_id = ?", device)
	}
	if limit > 0 {
		query = query.Limit(int64(limit))
	}
	if err := query.Scan(ctx); err != nil {
		return nil, err
	}

	entries := slices.Map(auditLogModels, func(auditLogModel *db.AuditLogModel) api.AuditLog {
		return modelToClientAuditLog(*auditLogModel)
	})
	return entries, c.withChanges(ctx, entries)
}

func (c *Core) ListConnectorKeys(ctx context.Context) ([]string, error) {
	return connector.Keys(), nil
}

func (c *Core) ConnectorSecretFields(ctx context.Context, connectorKey string) ([]api.SecretField, error) {
	con, err := connector.Resolve(connectorKey)
	if err != nil {
		return nil, err
	}

	return con.SecretFields(), nil
}

func (c *Core) DecommissionAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DecommissionProgressAccount, id api.AccountId, force bool) error {
	account, err := c.GetAccount(ctx, id)
	if err != nil {
		return err
	}

	// Same rule as deploy/verify: refuse to touch the target if the request
	// cannot be recorded.
	if err := c.writeAuditLog(ctx, c.bun, "account.decommission.requested", api.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "force", Value: strconv.FormatBool(force)},
	}); err != nil {
		return i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	remoteErr := c.decommissionTarget(ctx, account, userRequester, progress)
	recording := context.WithoutCancel(ctx)
	if remoteErr == nil {
		ctx = recording // the keys are gone from the host, so the account goes, too
	}

	details := api.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(id))},
		{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", account.Username, account.Host, account.Port)},
		{Key: "connector", Value: account.Connector},
		{Key: "force", Value: strconv.FormatBool(force)},
	}
	if remoteErr != nil {
		details = append(details, api.AuditLogDetail{Key: "result", Value: "error"}, api.AuditLogDetail{Key: "error", Value: remoteErr.Error()})
	} else {
		details = append(details, api.AuditLogDetail{Key: "result", Value: "success"})
	}
	if err := c.writeAuditLog(recording, c.bun, "account.decommission", details); err != nil {
		return errors.Join(remoteErr, i18n.WrapError(err, "errors.client.audit_write_failed"))
	}

	if remoteErr != nil {
		progress <- api.ProgressAccount{Progress: 1, Status: i18n.Text("client.status.error")}
		if !force {
			return remoteErr
		}
	}

	return c.deleteAccounts(ctx, true, id)
}

// decommissionTarget runs the connector's Decommission for an account and
// forwards its progress.
func (c *Core) decommissionTarget(ctx context.Context, account api.Account, userRequester connector.UserRequester, progress chan<- api.DecommissionProgressAccount) error {
	con, err := connector.Resolve(account.Connector)
	if err != nil {
		return err
	}

	secret, cache, err := c.accountSecretAndCache(ctx, con, account.Id)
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
