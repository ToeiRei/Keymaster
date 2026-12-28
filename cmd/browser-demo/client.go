//go:build js && wasm

package main

import (
	"context"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/browserview"
)

// Only the read methods used by Dashboard and read-only Accounts are supplied.
type snapshotClient struct {
	client.Client
	view     browserview.Snapshot
	accounts []client.Account
	dirty    []client.Account
}

func newSnapshotClient(view browserview.Snapshot) *snapshotClient {
	c := &snapshotClient{view: view}
	for _, summary := range view.Accounts {
		account := summary.ClientAccount()
		c.accounts = append(c.accounts, account)
		if slices.Contains(view.Dirty, account.Id) {
			c.dirty = append(c.dirty, account)
		}
	}
	return c
}

func (c *snapshotClient) ListAccounts(context.Context) ([]client.Account, error) {
	return c.accounts, nil
}

func (c *snapshotClient) ListAccountsDirty(context.Context) ([]client.Account, error) {
	return c.dirty, nil
}

func (c *snapshotClient) ListPublicKeys(context.Context) ([]client.PublicKey, error) {
	return c.view.Keys, nil
}

func (c *snapshotClient) ListRules(context.Context, bool) ([]client.Rule, error) {
	return c.view.Rules, nil
}

func (c *snapshotClient) ListTags(context.Context) ([]client.Tag, error) {
	return c.view.Tags, nil
}

func (c *snapshotClient) ListConnectorKeys(context.Context) ([]string, error) {
	return nil, nil
}

func (c *snapshotClient) ListServers(context.Context) ([]client.Server, error) {
	return c.view.Servers, nil
}

func (c *snapshotClient) ListAccountHealth(context.Context) ([]client.AccountHealth, error) {
	return c.view.Health, nil
}

func (c *snapshotClient) ListAuditLogs(_ context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
	var events []client.AuditLog
	for _, event := range c.view.Audit {
		if after > 0 && event.Id >= after {
			continue
		}
		events = append(events, event)
		if limit > 0 && len(events) == limit {
			break
		}
	}
	return events, nil
}

func (c *snapshotClient) ListAccountAccess(_ context.Context, id client.AccountId) ([]client.Access, error) {
	access := client.ResolveAccess(client.AccessData{Keys: c.view.Keys, Rules: c.view.Rules}, c.accounts, time.Now(), false)
	return access[id], nil
}
