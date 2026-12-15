// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package logged records the operational log of a [client.Client]: when an
// operation that changes data or touches a host starts and how it ends. It
// wraps any implementation, so the implementations stay free of it. Records
// carry ids, counts and flags only, never inputs such as key material,
// secrets or host names, and never error text; a failure is logged with its
// category (see [errcat.Of]). Opening the database happens before there is a
// client to wrap; the implementation logs that itself.
package logged

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/internal/errcat"
)

// Client logs the operations of the client it wraps; reads pass through.
type Client struct {
	client.Client
}

// *[Client] implements [client.Client]
var _ client.Client = (*Client)(nil)

// Wrap returns c with operational logging. Clients handed to a
// WithTransaction callback are wrapped as well.
func Wrap(c client.Client) client.Client {
	return &Client{c}
}

// start logs that an operation started and returns the function that logs
// how it ended.
func start(ctx context.Context, operation string, attrs ...any) func(error) {
	logger := slog.With("operation", operation).With(attrs...)
	logger.InfoContext(ctx, "operation started")
	return func(err error) {
		if err != nil {
			logger.ErrorContext(ctx, "operation failed", "error_category", errcat.Of(err))
		} else {
			logger.InfoContext(ctx, "operation completed")
		}
	}
}

// --- Lifecycle ---

// WithTransaction hands fn a logged client bound to the transaction.
func (c *Client) WithTransaction(ctx context.Context, fn func(ctx context.Context, c client.Client) error) error {
	return c.Client.WithTransaction(ctx, func(ctx context.Context, tx client.Client) error {
		return fn(ctx, Wrap(tx))
	})
}

// --- PublicKey Management ---

// CreatePublicKey logs the wrapped client's CreatePublicKey.
func (c *Client) CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	done := start(ctx, "public_key.create")
	created, err := c.Client.CreatePublicKey(ctx, key, comment, description, expiresAt)
	done(err)
	return created, err
}

// UpdatePublicKey logs the wrapped client's UpdatePublicKey.
func (c *Client) UpdatePublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	done := start(ctx, "public_key.update", "key_id", id)
	updated, err := c.Client.UpdatePublicKey(ctx, id, comment, description, expiresAt)
	done(err)
	return updated, err
}

// SetPublicKeyTags logs the wrapped client's SetPublicKeyTags.
func (c *Client) SetPublicKeyTags(ctx context.Context, id client.PublicKeyId, tags []string) error {
	done := start(ctx, "public_key.set_tags", "key_id", id, "count", len(tags))
	err := c.Client.SetPublicKeyTags(ctx, id, tags)
	done(err)
	return err
}

// DeletePublicKeys logs the wrapped client's DeletePublicKeys.
func (c *Client) DeletePublicKeys(ctx context.Context, ids ...client.PublicKeyId) error {
	done := start(ctx, "public_key.delete", "count", len(ids))
	err := c.Client.DeletePublicKeys(ctx, ids...)
	done(err)
	return err
}

// --- Account Management ---

// CreateAccount logs the wrapped client's CreateAccount.
func (c *Client) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	done := start(ctx, "account.create", "connector", connectorKey)
	created, err := c.Client.CreateAccount(ctx, username, host, port, description, connectorKey, connectorSecret)
	done(err)
	return created, err
}

// UpdateAccount logs the wrapped client's UpdateAccount.
func (c *Client) UpdateAccount(ctx context.Context, id client.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	done := start(ctx, "account.update", "account_id", id, "connector", connectorKey)
	updated, err := c.Client.UpdateAccount(ctx, id, username, host, port, description, connectorKey, connectorSecret)
	done(err)
	return updated, err
}

// SetAccountTags logs the wrapped client's SetAccountTags.
func (c *Client) SetAccountTags(ctx context.Context, id client.AccountId, tags []string) error {
	done := start(ctx, "account.set_tags", "account_id", id, "count", len(tags))
	err := c.Client.SetAccountTags(ctx, id, tags)
	done(err)
	return err
}

// SetAccountActive logs the wrapped client's SetAccountActive.
func (c *Client) SetAccountActive(ctx context.Context, id client.AccountId, active bool) (client.Account, error) {
	done := start(ctx, "account.set_active", "account_id", id, "active", active)
	updated, err := c.Client.SetAccountActive(ctx, id, active)
	done(err)
	return updated, err
}

// DeleteAccounts logs the wrapped client's DeleteAccounts.
func (c *Client) DeleteAccounts(ctx context.Context, ids ...client.AccountId) error {
	done := start(ctx, "account.delete", "count", len(ids))
	err := c.Client.DeleteAccounts(ctx, ids...)
	done(err)
	return err
}

// --- Tags and rules ---

// UpdateTag logs the wrapped client's UpdateTag; the tag's name and
// description are inputs and stay out.
func (c *Client) UpdateTag(ctx context.Context, name string, color string, description string) error {
	done := start(ctx, "tag.update")
	err := c.Client.UpdateTag(ctx, name, color, description)
	done(err)
	return err
}

// RenameTag logs the wrapped client's RenameTag.
func (c *Client) RenameTag(ctx context.Context, oldName string, newName string) error {
	done := start(ctx, "tag.rename")
	err := c.Client.RenameTag(ctx, oldName, newName)
	done(err)
	return err
}

// CreateRule logs the wrapped client's CreateRule: which kind each side
// is, not the tags it names.
func (c *Client) CreateRule(ctx context.Context, rule client.Rule) (client.Rule, error) {
	done := start(ctx, "rule.create", "key_id", rule.PublicKeyId, "key_tag", rule.PublicKeyTag != "",
		"account_id", rule.AccountId, "account_tag", rule.AccountTag != "", "expires", !rule.ExpiresAt.IsZero())
	created, err := c.Client.CreateRule(ctx, rule)
	done(err)
	return created, err
}

// UpdateRule logs the wrapped client's UpdateRule.
func (c *Client) UpdateRule(ctx context.Context, id client.RuleId, expiresAt time.Time) (client.Rule, error) {
	done := start(ctx, "rule.update", "rule_id", id, "expires", !expiresAt.IsZero())
	updated, err := c.Client.UpdateRule(ctx, id, expiresAt)
	done(err)
	return updated, err
}

// DeleteRule logs the wrapped client's DeleteRule.
func (c *Client) DeleteRule(ctx context.Context, id client.RuleId) error {
	done := start(ctx, "rule.delete", "rule_id", id)
	err := c.Client.DeleteRule(ctx, id)
	done(err)
	return err
}

// --- Deploy & Verify ---

// DeployAccount logs the wrapped client's DeployAccount.
func (c *Client) DeployAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccount, accountId client.AccountId) error {
	done := start(ctx, "account.deploy", "account_id", accountId)
	err := c.Client.DeployAccount(ctx, userRequester, progress, accountId)
	done(err)
	return err
}

// DeployAccounts logs the wrapped client's DeployAccounts.
func (c *Client) DeployAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccounts, accountIds ...client.AccountId) error {
	done := start(ctx, "account.deploy", "count", len(accountIds))
	err := c.Client.DeployAccounts(ctx, userRequester, progress, accountIds...)
	done(err)
	return err
}

// VerifyAccount logs the wrapped client's VerifyAccount.
func (c *Client) VerifyAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccount, accountId client.AccountId) error {
	done := start(ctx, "account.verify", "account_id", accountId)
	err := c.Client.VerifyAccount(ctx, userRequester, progress, accountId)
	done(err)
	return err
}

// VerifyAccounts logs the wrapped client's VerifyAccounts.
func (c *Client) VerifyAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccounts, accountIds ...client.AccountId) error {
	done := start(ctx, "account.verify", "count", len(accountIds))
	err := c.Client.VerifyAccounts(ctx, userRequester, progress, accountIds...)
	done(err)
	return err
}

// --- Onboarding and account lifecycle ---

// InspectHost logs the wrapped client's InspectHost.
func (c *Client) InspectHost(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, connectorKey string, host string, port int, username string, credentials *client.BootstrapCredentials) (client.HostInspection, error) {
	done := start(ctx, "account.inspect", "connector", connectorKey)
	inspection, err := c.Client.InspectHost(ctx, userRequester, progress, connectorKey, host, port, username, credentials)
	done(err)
	return inspection, err
}

// OnboardAccount logs the wrapped client's OnboardAccount.
func (c *Client) OnboardAccount(ctx context.Context, progress chan<- client.ProgressAccount, id client.OnboardingId, description string, tags []string, selectedKeys []int) (client.Account, error) {
	done := start(ctx, "account.onboard", "selected_count", len(selectedKeys), "tag_count", len(tags))
	account, err := c.Client.OnboardAccount(ctx, progress, id, description, tags, selectedKeys)
	done(err)
	return account, err
}

// CancelOnboarding logs the wrapped client's CancelOnboarding.
func (c *Client) CancelOnboarding(id client.OnboardingId) {
	// it has no context and cannot fail; it ends what InspectHost started
	done := start(context.Background(), "account.onboard_cancel")
	c.Client.CancelOnboarding(id)
	done(nil)
}

// DecommissionAccount logs the wrapped client's DecommissionAccount.
func (c *Client) DecommissionAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DecommissionProgressAccount, id client.AccountId, force bool) error {
	done := start(ctx, "account.decommission", "account_id", id, "force", force)
	err := c.Client.DecommissionAccount(ctx, userRequester, progress, id, force)
	done(err)
	return err
}

// RotateAccountKey logs the wrapped client's RotateAccountKey.
func (c *Client) RotateAccountKey(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
	done := start(ctx, "account.rotate_key", "account_id", id, "key_type", keyType)
	err := c.Client.RotateAccountKey(ctx, userRequester, progress, id, keyType)
	done(err)
	return err
}

// ProbeOnboarding logs the wrapped client's ProbeOnboarding.
func (c *Client) ProbeOnboarding(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.OnboardingId) (client.OnboardingProbe, error) {
	done := start(ctx, "account.probe", "onboarding_id", id)
	info, err := c.Client.ProbeOnboarding(ctx, userRequester, progress, id)
	done(err)
	return info, err
}

// ProbeAccount logs the wrapped client's ProbeAccount.
func (c *Client) ProbeAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId) ([]client.HostInfo, error) {
	done := start(ctx, "account.probe", "account_id", id)
	info, err := c.Client.ProbeAccount(ctx, userRequester, progress, id)
	done(err)
	return info, err
}

// CreateAccountTransfer logs the wrapped client's CreateAccountTransfer.
func (c *Client) CreateAccountTransfer(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, ttl time.Duration, w io.Writer) error {
	done := start(ctx, "account.transfer", "account_id", id, "ttl", ttl)
	err := c.Client.CreateAccountTransfer(ctx, userRequester, progress, id, ttl, w)
	done(err)
	return err
}

// --- Data ---

// ExportData logs the wrapped client's ExportData.
func (c *Client) ExportData(ctx context.Context, w io.Writer, opts client.ExportOptions) error {
	done := start(ctx, "database.export")
	err := c.Client.ExportData(ctx, w, opts)
	done(err)
	return err
}

// ImportData logs the wrapped client's ImportData.
func (c *Client) ImportData(ctx context.Context, r io.Reader, full bool) error {
	done := start(ctx, "database.import", "full", full)
	err := c.Client.ImportData(ctx, r, full)
	done(err)
	return err
}

// MaintainDatabase logs the wrapped client's MaintainDatabase.
func (c *Client) MaintainDatabase(ctx context.Context) error {
	done := start(ctx, "database.maintain")
	err := c.Client.MaintainDatabase(ctx)
	done(err)
	return err
}
