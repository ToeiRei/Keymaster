// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/core/db"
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
	entries map[api.OnboardingId]*onboardingEntry
}

func newOnboardingSessions() *onboardingSessions {
	return &onboardingSessions{entries: map[api.OnboardingId]*onboardingEntry{}}
}

func (s *onboardingSessions) add(entry *onboardingEntry) api.OnboardingId {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	id := api.OnboardingId(s.next)
	s.entries[id] = entry
	entry.timer = time.AfterFunc(onboardingIdleTimeout, func() { s.cancel(id) })
	return id
}

// take removes the entry and stops its idle timer; the caller must close it.
func (s *onboardingSessions) take(id api.OnboardingId) (*onboardingEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[id]
	if ok {
		delete(s.entries, id)
		entry.timer.Stop()
	}
	return entry, ok
}

// get returns the entry and starts its idle timeout again; it stays listed.
func (s *onboardingSessions) get(id api.OnboardingId) (*onboardingEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[id]
	if ok {
		entry.timer.Reset(onboardingIdleTimeout)
	}
	return entry, ok
}

func (s *onboardingSessions) cancel(id api.OnboardingId) {
	if entry, ok := s.take(id); ok {
		entry.session.Close()
	}
}

func (c *Core) NewBootstrapKey(ctx context.Context, connectorKey string) (api.BootstrapKey, error) {
	con, err := connector.Resolve(connectorKey)
	if err != nil {
		return api.BootstrapKey{}, err
	}
	privateKey, authorizedKey, err := con.NewBootstrapKey()
	if err != nil {
		return api.BootstrapKey{}, err
	}
	return api.BootstrapKey{PrivateKey: privateKey, AuthorizedKey: authorizedKey}, nil
}

// forwardProgress runs op and relays the connector progress it reports.
func forwardProgress(progress chan<- api.ProgressAccount, op func(connectorProgress chan<- connector.Progress)) {
	connectorProgress := make(chan connector.Progress)
	go func() {
		defer close(connectorProgress)
		op(connectorProgress)
	}()
	for cp := range connectorProgress {
		progress <- cp
	}
}

func (c *Core) InspectHost(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, connectorKey string, host string, port int, username string, credentials *api.BootstrapCredentials) (api.HostInspection, error) {
	if credentials != nil {
		defer credentials.Zero()
	}
	if err := checkPort(port); err != nil {
		return api.HostInspection{}, err
	}

	con, err := connector.Resolve(connectorKey)
	if err != nil {
		return api.HostInspection{}, err
	}

	exists, err := c.bun.NewSelect().
		Model((*db.AccountModel)(nil)).
		Where("username = ?", username).
		Where("host = ?", host).
		Where("port = ?", port).
		Exists(ctx)
	if err != nil {
		return api.HostInspection{}, err
	}
	if exists {
		return api.HostInspection{}, i18n.NewError("errors.client.account_exists", api.Address(username, host, port))
	}

	known, err := c.knownTargetCaches(ctx, con, connectorKey, host, port)
	if err != nil {
		return api.HostInspection{}, err
	}

	var session connector.OnboardingSession
	forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
		session, err = con.BeginOnboarding(ctx, connector.ConnectionData{User: username, Host: host, Port: port}, known, credentials, userRequester, connectorProgress)
	})
	if err != nil {
		return api.HostInspection{}, err
	}

	keys := session.ExistingKeys()
	for i := range keys {
		keys[i].Comment = api.ShortComment(keys[i].Comment)
	}
	id := c.onboarding.add(&onboardingEntry{
		con:          con,
		session:      session,
		connectorKey: connectorKey,
		username:     username,
		host:         host,
		port:         port,
		keys:         keys,
	})

	_, canProbe := session.(connector.ProbingSession)
	inspection := api.HostInspection{Id: id, Skipped: session.Skipped(), CanProbe: canProbe}
	if advisor, ok := session.(connector.OnboardingAdvisor); ok {
		inspection.Doubtful, inspection.NewKey = advisor.Doubtful(), advisor.NewKey()
	}
	for _, key := range keys {
		inspection.Keys = append(inspection.Keys, api.PublicKey{
			Algorithm: key.Algorithm,
			Data:      key.Data,
			Comment:   key.Comment,
			ExpiresAt: key.ExpiresAt,
		})
	}
	if len(keys) > 0 {
		if err := c.checkImports(ctx, &inspection); err != nil {
			c.onboarding.cancel(id)
			return api.HostInspection{}, err
		}
	}
	return inspection, nil
}

// checkImports tells what keeping the keys of in would bring with it.
func (c *Core) checkImports(ctx context.Context, in *api.HostInspection) error {
	return c.readInTx(ctx, func(ctx context.Context, c *Core) error {
		data, err := c.loadAccessData(ctx)
		if err != nil {
			return err
		}
		accounts, err := c.ListAccounts(ctx)
		if err != nil {
			return err
		}
		in.Checks = api.CheckImports(in.Keys, data, accounts, time.Now())
		return nil
	})
}

// knownTargetCaches returns the connector caches of the accounts already on
// the target, so onboarding another user there checks what they trust.
func (c *Core) knownTargetCaches(ctx context.Context, con connector.Connector, connectorKey string, host string, port int) ([]connector.Cache, error) {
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

// ProbeOnboarding implements [api.Service].
func (c *Core) ProbeOnboarding(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.OnboardingId) (api.OnboardingProbe, error) {
	entry, ok := c.onboarding.get(id)
	if !ok {
		return api.OnboardingProbe{}, i18n.NewError("errors.client.onboarding_not_found")
	}
	prober, ok := entry.session.(connector.ProbingSession)
	if !ok {
		return api.OnboardingProbe{}, i18n.NewError("errors.client.probe_unsupported", entry.connectorKey)
	}
	connection := api.AuditLogDetail{Key: "connection", Value: fmt.Sprintf("%s@%s:%d", entry.username, entry.host, entry.port)}
	if err := c.writeAuditLog(ctx, c.bun, "account.probe.requested", api.AuditLogDetails{connection}); err != nil {
		return api.OnboardingProbe{}, i18n.WrapError(err, "errors.client.audit_write_failed")
	}

	var (
		info     []api.HostInfo
		probeErr error
	)
	forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
		info, probeErr = prober.Probe(ctx, userRequester, connectorProgress)
	})

	details := api.AuditLogDetails{connection, {Key: "connector", Value: entry.connectorKey}}
	if probeErr != nil {
		details = append(details, api.AuditLogDetail{Key: "result", Value: "error"}, api.AuditLogDetail{Key: "error", Value: probeErr.Error()})
	} else {
		details = append(details, api.AuditLogDetail{Key: "result", Value: "success"})
	}
	if err := c.writeAuditLog(context.WithoutCancel(ctx), c.bun, "account.probe", details); err != nil {
		return api.OnboardingProbe{}, errors.Join(probeErr, i18n.WrapError(err, "errors.client.audit_write_failed"))
	}
	if probeErr != nil {
		return api.OnboardingProbe{}, probeErr
	}
	result := api.OnboardingProbe{Found: info}
	if advisor, ok := entry.session.(connector.OnboardingAdvisor); ok {
		result.NewKey = advisor.NewKey()
	}
	return result, nil
}

// CancelOnboarding implements [api.Service].
func (c *Core) CancelOnboarding(ctx context.Context, id api.OnboardingId) {
	c.onboarding.cancel(id)
}

func (c *Core) OnboardAccount(ctx context.Context, progress chan<- api.ProgressAccount, id api.OnboardingId, description string, tags []string, selectedKeys []int) (api.Account, error) {
	// before taking the session: bad tags must not cost the inspection
	tags, err := api.NormalizeTags(tags)
	if err != nil {
		return api.Account{}, err
	}

	entry, ok := c.onboarding.take(id)
	if !ok {
		return api.Account{}, i18n.NewError("errors.client.onboarding_not_found")
	}
	defer entry.session.Close()

	// pick the imported keys, dropping duplicates
	type keyIdentity struct{ algorithm, data string }
	picked := map[keyIdentity]bool{}
	var imported []connector.DeployRecord
	for _, index := range selectedKeys {
		if index < 0 || index >= len(entry.keys) {
			return api.Account{}, i18n.NewError("errors.client.onboarding_bad_selection", index)
		}
		record := entry.keys[index]
		identity := keyIdentity{record.Algorithm, record.Data}
		if !picked[identity] {
			picked[identity] = true
			imported = append(imported, record)
		}
	}

	// The account has no id yet: resolve it as account -1 (0 in a rule means
	// all accounts) with its tags and rules for the imported keys, so it gets
	// the file a later deploy writes and is not dirty.
	pendingAccount := api.Account{Id: -1, Tags: tags}
	data, err := c.accessData(ctx)
	if err != nil {
		return api.Account{}, err
	}
	now := time.Now()
	// keys rules already give the account (for all accounts or by its tags)
	// for as long as the key lives; one a rule gives only until an earlier
	// date still gets a rule of its own, or it would leave with that rule
	reached := map[keyIdentity]bool{}
	for _, a := range api.ResolveAccess(data, []api.Account{pendingAccount}, now, false)[pendingAccount.Id] {
		if a.ExpiresAt.Equal(a.PublicKey.ExpiresAt) {
			reached[keyIdentity{a.PublicKey.Algorithm, a.PublicKey.Data}] = true
		}
	}
	existing := map[keyIdentity]api.PublicKey{}
	var pending api.PublicKeyId
	for _, k := range data.Keys {
		pending = max(pending, k.Id)
		identity := keyIdentity{k.Algorithm, k.Data}
		if old, ok := existing[identity]; !ok || k.Id < old.Id {
			existing[identity] = k
		}
	}

	// existing keys are reused; keys other rules give the account need no
	// rule of their own, so they leave again with that rule or the tag
	type givenKey struct {
		model db.PublicKeyModel
		isNew bool
	}
	var given []givenKey
	for _, record := range imported {
		identity := keyIdentity{record.Algorithm, record.Data}
		if reached[identity] {
			continue
		}
		if k, ok := existing[identity]; ok {
			given = append(given, givenKey{db.PublicKeyModel{ID: int(k.Id), Algorithm: k.Algorithm, Data: k.Data, Comment: k.Comment}, false})
			data.Rules = append(data.Rules, api.Rule{PublicKeyId: k.Id, AccountId: pendingAccount.Id})
			continue
		}
		comment := strings.TrimSpace(record.Comment)
		if comment == "" {
			comment = api.Address(entry.username, entry.host, entry.port)
		}
		given = append(given, givenKey{db.PublicKeyModel{Algorithm: record.Algorithm, Data: record.Data, Comment: comment}, true})
		// Stand-in ids for the keys stored below: the database hands out
		// larger ids than any existing key, in insert order, so the records
		// sort the same as on a later deploy.
		pending++
		data.Keys = append(data.Keys, api.PublicKey{Id: pending, Algorithm: record.Algorithm, Data: record.Data, Comment: comment})
		data.Rules = append(data.Rules, api.Rule{PublicKeyId: pending, AccountId: pendingAccount.Id})
	}
	records := deployRecords(api.ResolveAccess(data, []api.Account{pendingAccount}, now, false)[pendingAccount.Id])

	var secret connector.Secret
	var cache connector.Cache
	forwardProgress(progress, func(connectorProgress chan<- connector.Progress) {
		secret, cache, err = entry.session.Complete(ctx, records, 1, connectorProgress)
	})
	if err != nil {
		return api.Account{}, err
	}

	serializedSecret, err := secret.Serialize()
	if err != nil {
		return api.Account{}, i18n.WrapError(err, "errors.client.onboarding_commit")
	}
	serializedCache, err := cache.Serialize()
	if err != nil {
		return api.Account{}, i18n.WrapError(err, "errors.client.onboarding_commit")
	}

	accountModel := db.AccountModel{
		Username:        entry.username,
		Host:            entry.host,
		Port:            entry.port,
		Description:     description,
		Serial:          1,
		IsActive:        true,
		Connector:       entry.connectorKey,
		ConnectorSecret: serializedSecret,
		ConnectorCache:  serializedCache,
	}

	// The remote file is already written at this point, so a failure here
	// leaves the host managed but unknown to the database; cancelling must not
	// cause one.
	err = c.runInTx(context.WithoutCancel(ctx), func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&accountModel).Exec(ctx); db.IsUniqueViolation(err) {
			return i18n.NewError("errors.client.account_exists", api.Address(accountModel.Username, accountModel.Host, accountModel.Port))
		} else if err != nil {
			return err
		}
		if len(tags) > 0 {
			rows := make([]db.AccountTagModel, len(tags))
			for i, tag := range tags {
				rows[i] = db.AccountTagModel{AccountId: accountModel.ID, Tag: tag}
			}
			if _, err := tx.NewInsert().Model(&rows).Exec(ctx); err != nil {
				return err
			}
		}
		keyIds := make([]api.PublicKeyId, 0, len(given))
		for i := range given {
			if given[i].isNew {
				if _, err := tx.NewInsert().Model(&given[i].model).Exec(ctx); err != nil {
					return err
				}
				if err := c.writeChange(ctx, tx, "public_key.create", api.AuditLogDetails{
					{Key: "id", Value: strconv.Itoa(given[i].model.ID)},
					{Key: "algorithm", Value: given[i].model.Algorithm},
					{Key: "data", Value: given[i].model.Data},
					{Key: "comment", Value: given[i].model.Comment},
					{Key: "expiresAt", Value: auditTime(time.Time{})},
				}, watch{touched{keys: []int{given[i].model.ID}}, nil, false}); err != nil {
					return err
				}
			}
			rule := clientRuleToModel(api.Rule{PublicKeyId: api.PublicKeyId(given[i].model.ID), AccountId: api.AccountId(accountModel.ID)})
			if _, err := tx.NewInsert().Model(&rule).Exec(ctx); err != nil {
				return err
			}
			if err := c.writeChange(ctx, tx, "rule.create", ruleAudit(modelToClientRule(rule)), watch{touched{rules: []int{rule.ID}}, nil, false}); err != nil {
				return err
			}
			keyIds = append(keyIds, api.PublicKeyId(given[i].model.ID))
		}
		return c.writeChange(ctx, tx, "account.onboard", api.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(accountModel.ID)},
			{Key: "username", Value: entry.username},
			{Key: "host", Value: entry.host},
			{Key: "port", Value: strconv.Itoa(entry.port)},
			{Key: "description", Value: description},
			{Key: "connector", Value: entry.connectorKey},
			{Key: "tags", Value: strings.Join(tags, ", ")},
			{Key: "importedKeys", Value: auditIds(keyIds)},
			{Key: "skippedLines", Value: strconv.Itoa(len(entry.session.Skipped()))},
		}, watch{touched{accounts: []int{accountModel.ID}, accountTags: []int{accountModel.ID}}, nil, true})
	})
	if err != nil {
		return api.Account{}, i18n.WrapError(err, "errors.client.onboarding_commit")
	}

	account, err := modelToClientAccount(accountModel)
	if len(tags) > 0 {
		account.Tags = tags
	}
	return account, err
}
