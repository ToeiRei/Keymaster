// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
)

// onboardingIdleTimeout bounds how long an inspected host keeps its connection.
const onboardingIdleTimeout = 15 * time.Minute

type onboardingEntry struct {
	con          connector.Connector
	session      connector.OnboardingSession
	connectorKey string
	username     string
	host         string
	port         int
	keys         []connector.DeployRecord
	timer        *time.Timer
}

// onboardingSessions holds inspected hosts in memory only; credentials and
// sessions are never persisted. It is shared between a client and its
// transaction-bound copies.
type onboardingSessions struct {
	mu      sync.Mutex
	next    int
	entries map[client.OnboardingId]*onboardingEntry
}

func newOnboardingSessions() *onboardingSessions {
	return &onboardingSessions{entries: map[client.OnboardingId]*onboardingEntry{}}
}

func (s *onboardingSessions) add(entry *onboardingEntry) client.OnboardingId {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	id := client.OnboardingId(s.next)
	s.entries[id] = entry
	entry.timer = time.AfterFunc(onboardingIdleTimeout, func() { s.cancel(id) })
	return id
}

// take removes the entry and stops its idle timer; the caller must close it.
func (s *onboardingSessions) take(id client.OnboardingId) (*onboardingEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[id]
	if ok {
		delete(s.entries, id)
		entry.timer.Stop()
	}
	return entry, ok
}

func (s *onboardingSessions) cancel(id client.OnboardingId) {
	if entry, ok := s.take(id); ok {
		entry.session.Close()
	}
}

func (c *Client) NewBootstrapKey(ctx context.Context, connectorKey string) (client.BootstrapKey, error) {
	con, err := connector.Resolve(connectorKey)
	if err != nil {
		return client.BootstrapKey{}, err
	}
	privateKey, authorizedKey, err := con.NewBootstrapKey()
	if err != nil {
		return client.BootstrapKey{}, err
	}
	return client.BootstrapKey{PrivateKey: privateKey, AuthorizedKey: authorizedKey}, nil
}

// forwardProgress runs op and relays the connector progress it reports.
func forwardProgress(progress chan<- client.ProgressAccount, op func(connectorProgress chan<- connector.Progress)) {
	connectorProgress := make(chan connector.Progress)
	go func() {
		defer close(connectorProgress)
		op(connectorProgress)
	}()
	for cp := range connectorProgress {
		progress <- cp
	}
}

func (c *Client) InspectHost(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, connectorKey string, host string, port int, username string, credentials *client.BootstrapCredentials) (_ client.HostInspection, err error) {
	done := logOperation(ctx, "account.inspect")
	defer func() { done(err) }()
	if credentials != nil {
		defer credentials.Zero()
	}

	con, err := connector.Resolve(connectorKey)
	if err != nil {
		return client.HostInspection{}, err
	}

	exists, err := c.bun.NewSelect().
		Model((*db.AccountModel)(nil)).
		Where("username = ?", username).
		Where("host = ?", host).
		Exists(ctx)
	if err != nil {
		return client.HostInspection{}, err
	}
	if exists {
		return client.HostInspection{}, i18n.NewError("errors.client.account_exists", username, host)
	}

	known, err := c.knownTargetCaches(ctx, con, connectorKey, host, port)
	if err != nil {
		return client.HostInspection{}, err
	}

	var session connector.OnboardingSession
	forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
		session, err = con.BeginOnboarding(ctx, connector.ConnectionData{User: username, Host: host, Port: port}, known, credentials, userRequester, connectorProgress)
	})
	if err != nil {
		return client.HostInspection{}, err
	}

	keys := session.ExistingKeys()
	id := c.onboarding.add(&onboardingEntry{
		con:          con,
		session:      session,
		connectorKey: connectorKey,
		username:     username,
		host:         host,
		port:         port,
		keys:         keys,
	})

	inspection := client.HostInspection{Id: id, Skipped: session.Skipped()}
	for _, key := range keys {
		inspection.Keys = append(inspection.Keys, client.PublicKey{
			Algorithm: key.Algorithm,
			Data:      key.Data,
			Comment:   key.Comment,
			ExpiresAt: key.ExpiresAt,
		})
	}
	return inspection, nil
}

// knownTargetCaches returns the connector caches of the accounts already on
// the target, so onboarding another user there checks what they trust.
func (c *Client) knownTargetCaches(ctx context.Context, con connector.Connector, connectorKey string, host string, port int) ([]connector.Cache, error) {
	var rawCaches []string
	if err := c.bun.NewSelect().
		Model((*db.AccountModel)(nil)).
		Column("connector_cache").
		Where("connector = ?", connectorKey).
		Where("host = ?", host).
		Where("port = ?", port).
		Scan(ctx, &rawCaches); err != nil {
		return nil, err
	}
	known := make([]connector.Cache, 0, len(rawCaches))
	for _, raw := range rawCaches {
		cache, err := con.ParseCache(raw)
		if err != nil {
			return nil, err
		}
		known = append(known, cache)
	}
	return known, nil
}

func (c *Client) CancelOnboarding(id client.OnboardingId) {
	c.onboarding.cancel(id)
}

func (c *Client) OnboardAccount(ctx context.Context, progress chan<- client.ProgressAccount, id client.OnboardingId, description string, selectedKeys []int) (_ client.Account, err error) {
	done := logOperation(ctx, "account.onboard", "selected_count", len(selectedKeys))
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return client.Account{}, err
	}
	defer func() { err = errors.Join(err, release()) }()
	entry, ok := c.onboarding.take(id)
	if !ok {
		return client.Account{}, i18n.NewError("errors.client.onboarding_not_found")
	}
	defer entry.session.Close()

	// pick the imported keys, dropping duplicates
	type keyIdentity struct{ algorithm, data string }
	picked := map[keyIdentity]bool{}
	var imported []connector.DeployRecord
	for _, index := range selectedKeys {
		if index < 0 || index >= len(entry.keys) {
			return client.Account{}, i18n.NewError("errors.client.onboarding_bad_selection", index)
		}
		record := entry.keys[index]
		identity := keyIdentity{record.Algorithm, record.Data}
		if !picked[identity] {
			picked[identity] = true
			imported = append(imported, record)
		}
	}

	// the same key set a later deploy would write, so the account is not dirty
	var globalModels []db.PublicKeyModel
	now := time.Now()
	if err := c.bun.NewSelect().
		Model(&globalModels).
		Where("(expires_at IS NULL OR expires_at > ?)", now).
		Where("is_global = ?", true).
		Scan(ctx); err != nil {
		return client.Account{}, err
	}
	var records []connector.DeployRecord
	global := map[keyIdentity]bool{}
	for _, m := range globalModels {
		global[keyIdentity{m.Algorithm, m.Data}] = true
		records = append(records, connector.DeployRecord{
			Algorithm: m.Algorithm, Data: m.Data, Comment: m.Comment, IsGlobal: true, ExpiresAt: m.ExpiresAt.Time,
		})
	}

	// existing non-global keys are reused; keys that are already global need no link
	type linkedKey struct {
		model db.PublicKeyModel
		isNew bool
	}
	var linked []linkedKey
	for _, record := range imported {
		if global[keyIdentity{record.Algorithm, record.Data}] {
			continue
		}
		model := db.PublicKeyModel{Algorithm: record.Algorithm, Data: record.Data}
		err := c.bun.NewSelect().
			Model(&model).
			Where("algorithm = ?", record.Algorithm).
			Where("data = ?", record.Data).
			Limit(1).
			Scan(ctx)
		switch {
		case err == nil:
			linked = append(linked, linkedKey{model, false})
			record.Comment = model.Comment
			record.ExpiresAt = model.ExpiresAt.Time
		case errors.Is(err, sql.ErrNoRows):
			record.Comment = strings.TrimSpace(record.Comment)
			if record.Comment == "" {
				record.Comment = entry.username + "@" + entry.host
			}
			model.Comment = record.Comment
			linked = append(linked, linkedKey{model, true})
		default:
			return client.Account{}, err
		}
		records = append(records, record)
	}

	var secret connector.Secret
	var cache connector.Cache
	forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
		secret, cache, err = entry.session.Complete(ctx, records, 0, connectorProgress)
	})
	if err != nil {
		return client.Account{}, err
	}

	serializedSecret, err := secret.Serialize()
	if err != nil {
		return client.Account{}, i18n.WrapError(err, "errors.client.onboarding_commit")
	}
	serializedCache, err := cache.Serialize()
	if err != nil {
		return client.Account{}, i18n.WrapError(err, "errors.client.onboarding_commit")
	}

	accountModel := db.AccountModel{
		Username:        entry.username,
		Host:            entry.host,
		Port:            entry.port,
		Description:     description,
		IsActive:        true,
		Connector:       entry.connectorKey,
		ConnectorSecret: serializedSecret,
		ConnectorCache:  serializedCache,
	}

	// The remote file is already written at this point, so a failure here
	// leaves the host managed but unknown to the database; cancelling must not
	// cause one.
	err = c.bun.RunInTx(context.WithoutCancel(ctx), nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&accountModel).Exec(ctx); err != nil {
			return err
		}
		keyIds := make([]client.PublicKeyId, 0, len(linked))
		for i := range linked {
			if linked[i].isNew {
				if _, err := tx.NewInsert().Model(&linked[i].model).Exec(ctx); err != nil {
					return err
				}
				if err := c.writeAuditLog(ctx, tx, "public_key.create", client.AuditLogDetails{
					{Key: "id", Value: strconv.Itoa(linked[i].model.ID)},
					{Key: "algorithm", Value: linked[i].model.Algorithm},
					{Key: "data", Value: linked[i].model.Data},
					{Key: "comment", Value: linked[i].model.Comment},
					{Key: "isGlobal", Value: "false"},
					{Key: "expiresAt", Value: auditTime(time.Time{})},
				}); err != nil {
					return err
				}
			}
			link := db.LinkModel{AccountId: accountModel.ID, PublicKeyId: linked[i].model.ID}
			if _, err := tx.NewInsert().Model(&link).Exec(ctx); err != nil {
				return err
			}
			keyIds = append(keyIds, client.PublicKeyId(linked[i].model.ID))
		}
		return c.writeAuditLog(ctx, tx, "account.onboard", client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(accountModel.ID)},
			{Key: "username", Value: entry.username},
			{Key: "host", Value: entry.host},
			{Key: "port", Value: strconv.Itoa(entry.port)},
			{Key: "description", Value: description},
			{Key: "connector", Value: entry.connectorKey},
			{Key: "importedKeys", Value: auditIds(keyIds)},
			{Key: "skippedLines", Value: strconv.Itoa(len(entry.session.Skipped()))},
		})
	})
	if err != nil {
		return client.Account{}, i18n.WrapError(err, "errors.client.onboarding_commit")
	}

	return modelToClientAccount(accountModel)
}
