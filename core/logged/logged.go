// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package logged records the operational log of a [api.Service]: when an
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

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/internal/errcat"
)

// Service logs the operations of the service it wraps; reads pass through.
type Service struct {
	api.Service
}

// *[Service] implements [api.Service]
var _ api.Service = (*Service)(nil)

// Wrap returns c with operational logging.
func Wrap(c api.Service) api.Service {
	return &Service{c}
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

// --- PublicKey Management ---

// CreatePublicKey logs the wrapped service's CreatePublicKey.
func (c *Service) CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (api.PublicKey, error) {
	done := start(ctx, "public_key.create")
	created, err := c.Service.CreatePublicKey(ctx, key, comment, description, expiresAt)
	done(err)
	return created, err
}

// UpdatePublicKey logs the wrapped service's UpdatePublicKey.
func (c *Service) UpdatePublicKey(ctx context.Context, id api.PublicKeyId, comment string, description string, expiresAt time.Time) (api.PublicKey, error) {
	done := start(ctx, "public_key.update", "key_id", id)
	updated, err := c.Service.UpdatePublicKey(ctx, id, comment, description, expiresAt)
	done(err)
	return updated, err
}

// SetPublicKeyTags logs the wrapped service's SetPublicKeyTags.
func (c *Service) SetPublicKeyTags(ctx context.Context, id api.PublicKeyId, tags []string) error {
	done := start(ctx, "public_key.set_tags", "key_id", id, "count", len(tags))
	err := c.Service.SetPublicKeyTags(ctx, id, tags)
	done(err)
	return err
}

// AddPublicKey logs the wrapped service's AddPublicKey.
func (c *Service) AddPublicKey(ctx context.Context, k api.NewPublicKey) (api.PublicKey, error) {
	done := start(ctx, "public_key.create", "tag_count", len(k.Tags), "all_accounts", k.AllAccounts)
	created, err := c.Service.AddPublicKey(ctx, k)
	done(err)
	return created, err
}

// EditPublicKey logs the wrapped service's EditPublicKey.
func (c *Service) EditPublicKey(ctx context.Context, id api.PublicKeyId, comment string, description string, expiresAt time.Time, tags []string) (api.PublicKey, error) {
	done := start(ctx, "public_key.update", "key_id", id, "tag_count", len(tags))
	updated, err := c.Service.EditPublicKey(ctx, id, comment, description, expiresAt, tags)
	done(err)
	return updated, err
}

// ChangeKeyTags logs the wrapped service's ChangeKeyTags.
func (c *Service) ChangeKeyTags(ctx context.Context, ids []api.PublicKeyId, add []string, remove []string) error {
	done := start(ctx, "public_key.change_tags", "count", len(ids), "add_count", len(add), "remove_count", len(remove))
	err := c.Service.ChangeKeyTags(ctx, ids, add, remove)
	done(err)
	return err
}

// DeletePublicKeys logs the wrapped service's DeletePublicKeys.
func (c *Service) DeletePublicKeys(ctx context.Context, ids ...api.PublicKeyId) error {
	done := start(ctx, "public_key.delete", "count", len(ids))
	err := c.Service.DeletePublicKeys(ctx, ids...)
	done(err)
	return err
}

// --- Account Management ---

// CreateAccount logs the wrapped service's CreateAccount.
func (c *Service) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (api.Account, error) {
	done := start(ctx, "account.create", "connector", connectorKey)
	created, err := c.Service.CreateAccount(ctx, username, host, port, description, connectorKey, connectorSecret)
	done(err)
	return created, err
}

// UpdateAccount logs the wrapped service's UpdateAccount.
func (c *Service) UpdateAccount(ctx context.Context, id api.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (api.Account, error) {
	done := start(ctx, "account.update", "account_id", id, "connector", connectorKey)
	updated, err := c.Service.UpdateAccount(ctx, id, username, host, port, description, connectorKey, connectorSecret)
	done(err)
	return updated, err
}

// SetAccountTags logs the wrapped service's SetAccountTags.
func (c *Service) SetAccountTags(ctx context.Context, id api.AccountId, tags []string) error {
	done := start(ctx, "account.set_tags", "account_id", id, "count", len(tags))
	err := c.Service.SetAccountTags(ctx, id, tags)
	done(err)
	return err
}

// AddAccount logs the wrapped service's AddAccount.
func (c *Service) AddAccount(ctx context.Context, d api.AccountData) (api.Account, error) {
	done := start(ctx, "account.create", "connector", d.Connector, "tag_count", len(d.Tags))
	created, err := c.Service.AddAccount(ctx, d)
	done(err)
	return created, err
}

// EditAccount logs the wrapped service's EditAccount.
func (c *Service) EditAccount(ctx context.Context, id api.AccountId, d api.AccountData) (api.Account, error) {
	done := start(ctx, "account.update", "account_id", id, "connector", d.Connector, "tag_count", len(d.Tags))
	updated, err := c.Service.EditAccount(ctx, id, d)
	done(err)
	return updated, err
}

// ChangeAccountTags logs the wrapped service's ChangeAccountTags.
func (c *Service) ChangeAccountTags(ctx context.Context, ids []api.AccountId, add []string, remove []string) error {
	done := start(ctx, "account.change_tags", "count", len(ids), "add_count", len(add), "remove_count", len(remove))
	err := c.Service.ChangeAccountTags(ctx, ids, add, remove)
	done(err)
	return err
}

// SetAccountsActive logs the wrapped service's SetAccountsActive.
func (c *Service) SetAccountsActive(ctx context.Context, active bool, ids ...api.AccountId) error {
	done := start(ctx, "account.set_active", "count", len(ids), "active", active)
	err := c.Service.SetAccountsActive(ctx, active, ids...)
	done(err)
	return err
}

// SetAccountActive logs the wrapped service's SetAccountActive.
func (c *Service) SetAccountActive(ctx context.Context, id api.AccountId, active bool) (api.Account, error) {
	done := start(ctx, "account.set_active", "account_id", id, "active", active)
	updated, err := c.Service.SetAccountActive(ctx, id, active)
	done(err)
	return updated, err
}

// DeleteAccounts logs the wrapped service's DeleteAccounts.
func (c *Service) DeleteAccounts(ctx context.Context, ids ...api.AccountId) error {
	done := start(ctx, "account.delete", "count", len(ids))
	err := c.Service.DeleteAccounts(ctx, ids...)
	done(err)
	return err
}

// --- Tags and rules ---

// UpdateTag logs the wrapped service's UpdateTag; the tag's name and
// description are inputs and stay out.
func (c *Service) UpdateTag(ctx context.Context, name string, color string, description string) error {
	done := start(ctx, "tag.update")
	err := c.Service.UpdateTag(ctx, name, color, description)
	done(err)
	return err
}

// RenameTag logs the wrapped service's RenameTag.
func (c *Service) RenameTag(ctx context.Context, oldName string, newName string) error {
	done := start(ctx, "tag.rename")
	err := c.Service.RenameTag(ctx, oldName, newName)
	done(err)
	return err
}

// EditTag logs the wrapped service's EditTag.
func (c *Service) EditTag(ctx context.Context, name string, t api.Tag) error {
	done := start(ctx, "tag.edit", "renamed", t.Name != name)
	err := c.Service.EditTag(ctx, name, t)
	done(err)
	return err
}

// MergeTags logs the wrapped service's MergeTags.
func (c *Service) MergeTags(ctx context.Context, others []string, keep string) error {
	done := start(ctx, "tag.merge", "count", len(others))
	err := c.Service.MergeTags(ctx, others, keep)
	done(err)
	return err
}

// DeleteTags logs the wrapped service's DeleteTags.
func (c *Service) DeleteTags(ctx context.Context, names ...string) error {
	done := start(ctx, "tag.delete", "count", len(names))
	err := c.Service.DeleteTags(ctx, names...)
	done(err)
	return err
}

// CreateRule logs the wrapped service's CreateRule: which kind each side
// is, not the tags it names.
func (c *Service) CreateRule(ctx context.Context, rule api.Rule) (api.Rule, error) {
	done := start(ctx, "rule.create", "key_id", rule.PublicKeyId, "key_tag", rule.PublicKeyTag != "",
		"account_id", rule.AccountId, "account_tag", rule.AccountTag != "", "expires", !rule.ExpiresAt.IsZero())
	created, err := c.Service.CreateRule(ctx, rule)
	done(err)
	return created, err
}

// UpdateRule logs the wrapped service's UpdateRule.
func (c *Service) UpdateRule(ctx context.Context, id api.RuleId, expiresAt time.Time) (api.Rule, error) {
	done := start(ctx, "rule.update", "rule_id", id, "expires", !expiresAt.IsZero())
	updated, err := c.Service.UpdateRule(ctx, id, expiresAt)
	done(err)
	return updated, err
}

// DeleteRule logs the wrapped service's DeleteRule.
func (c *Service) DeleteRule(ctx context.Context, id api.RuleId) error {
	done := start(ctx, "rule.delete", "rule_id", id)
	err := c.Service.DeleteRule(ctx, id)
	done(err)
	return err
}

// DeleteRules logs the wrapped service's DeleteRules.
func (c *Service) DeleteRules(ctx context.Context, ids ...api.RuleId) error {
	done := start(ctx, "rule.delete", "count", len(ids))
	err := c.Service.DeleteRules(ctx, ids...)
	done(err)
	return err
}

// ChangeRules logs the wrapped service's ChangeRules.
func (c *Service) ChangeRules(ctx context.Context, create []api.Rule, remove []api.RuleId) error {
	done := start(ctx, "rule.change", "created", len(create), "deleted", len(remove))
	err := c.Service.ChangeRules(ctx, create, remove)
	done(err)
	return err
}

// --- Deploy & Verify ---

// DeployAccount logs the wrapped service's DeployAccount.
func (c *Service) DeployAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DeployProgressAccount, accountId api.AccountId) error {
	done := start(ctx, "account.deploy", "account_id", accountId)
	err := c.Service.DeployAccount(ctx, userRequester, progress, accountId)
	done(err)
	return err
}

// DeployAccounts logs the wrapped service's DeployAccounts.
func (c *Service) DeployAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DeployProgressAccounts, accountIds ...api.AccountId) error {
	done := start(ctx, "account.deploy", "count", len(accountIds))
	err := c.Service.DeployAccounts(ctx, userRequester, progress, accountIds...)
	done(err)
	return err
}

// VerifyAccount logs the wrapped service's VerifyAccount.
func (c *Service) VerifyAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccount, accountId api.AccountId) error {
	done := start(ctx, "account.verify", "account_id", accountId)
	err := c.Service.VerifyAccount(ctx, userRequester, progress, accountId)
	done(err)
	return err
}

// VerifyAccounts logs the wrapped service's VerifyAccounts.
func (c *Service) VerifyAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccounts, accountIds ...api.AccountId) error {
	done := start(ctx, "account.verify", "count", len(accountIds))
	err := c.Service.VerifyAccounts(ctx, userRequester, progress, accountIds...)
	done(err)
	return err
}

// CompareAccounts logs the wrapped service's CompareAccounts.
func (c *Service) CompareAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccounts, accountIds ...api.AccountId) ([]api.Difference, error) {
	done := start(ctx, "account.compare", "count", len(accountIds))
	differences, err := c.Service.CompareAccounts(ctx, userRequester, progress, accountIds...)
	done(err)
	return differences, err
}

// --- Onboarding and account lifecycle ---

// InspectHost logs the wrapped service's InspectHost.
func (c *Service) InspectHost(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, connectorKey string, host string, port int, username string, credentials *api.BootstrapCredentials) (api.HostInspection, error) {
	done := start(ctx, "account.inspect", "connector", connectorKey)
	inspection, err := c.Service.InspectHost(ctx, userRequester, progress, connectorKey, host, port, username, credentials)
	done(err)
	return inspection, err
}

// OnboardAccount logs the wrapped service's OnboardAccount.
func (c *Service) OnboardAccount(ctx context.Context, progress chan<- api.ProgressAccount, id api.OnboardingId, description string, tags []string, selectedKeys []int) (api.Account, error) {
	done := start(ctx, "account.onboard", "selected_count", len(selectedKeys), "tag_count", len(tags))
	account, err := c.Service.OnboardAccount(ctx, progress, id, description, tags, selectedKeys)
	done(err)
	return account, err
}

// CancelOnboarding logs the wrapped service's CancelOnboarding.
func (c *Service) CancelOnboarding(ctx context.Context, id api.OnboardingId) {
	// it cannot fail; it ends what InspectHost started
	done := start(ctx, "account.onboard_cancel")
	c.Service.CancelOnboarding(ctx, id)
	done(nil)
}

// DecommissionAccount logs the wrapped service's DecommissionAccount.
func (c *Service) DecommissionAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DecommissionProgressAccount, id api.AccountId, force bool) error {
	done := start(ctx, "account.decommission", "account_id", id, "force", force)
	err := c.Service.DecommissionAccount(ctx, userRequester, progress, id, force)
	done(err)
	return err
}

// RotateAccountKey logs the wrapped service's RotateAccountKey.
func (c *Service) RotateAccountKey(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.AccountId, keyType string) error {
	done := start(ctx, "account.rotate_key", "account_id", id, "key_type", keyType)
	err := c.Service.RotateAccountKey(ctx, userRequester, progress, id, keyType)
	done(err)
	return err
}

// RotateAccountKeys logs the wrapped service's RotateAccountKeys.
func (c *Service) RotateAccountKeys(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccounts, keyType string, ids ...api.AccountId) error {
	done := start(ctx, "account.rotate_key", "count", len(ids), "key_type", keyType)
	err := c.Service.RotateAccountKeys(ctx, userRequester, progress, keyType, ids...)
	done(err)
	return err
}

// ProbeOnboarding logs the wrapped service's ProbeOnboarding.
func (c *Service) ProbeOnboarding(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.OnboardingId) (api.OnboardingProbe, error) {
	done := start(ctx, "account.probe", "onboarding_id", id)
	info, err := c.Service.ProbeOnboarding(ctx, userRequester, progress, id)
	done(err)
	return info, err
}

// ProbeAccount logs the wrapped service's ProbeAccount.
func (c *Service) ProbeAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.AccountId) ([]api.HostInfo, error) {
	done := start(ctx, "account.probe", "account_id", id)
	info, err := c.Service.ProbeAccount(ctx, userRequester, progress, id)
	done(err)
	return info, err
}

// CreateAccountTransfer logs the wrapped service's CreateAccountTransfer.
func (c *Service) CreateAccountTransfer(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.AccountId, ttl time.Duration, w io.Writer) error {
	done := start(ctx, "account.transfer", "account_id", id, "ttl", ttl)
	err := c.Service.CreateAccountTransfer(ctx, userRequester, progress, id, ttl, w)
	done(err)
	return err
}

// --- Data ---

// ExportData logs the wrapped service's ExportData.
func (c *Service) ExportData(ctx context.Context, w io.Writer, opts api.ExportOptions) error {
	done := start(ctx, "database.export")
	err := c.Service.ExportData(ctx, w, opts)
	done(err)
	return err
}

// ImportData logs the wrapped service's ImportData.
func (c *Service) ImportData(ctx context.Context, r io.Reader) error {
	done := start(ctx, "database.import")
	err := c.Service.ImportData(ctx, r)
	done(err)
	return err
}

// MaintainDatabase logs the wrapped service's MaintainDatabase.
func (c *Service) MaintainDatabase(ctx context.Context) error {
	done := start(ctx, "database.maintain")
	err := c.Service.MaintainDatabase(ctx)
	done(err)
	return err
}

// --- Devices ---

// AddDevice logs the wrapped service's AddDevice.
func (c *Service) AddDevice(ctx context.Context, name string, publicKey string) (api.Device, error) {
	done := start(ctx, "device.create")
	result, err := c.Service.AddDevice(ctx, name, publicKey)
	done(err)
	return result, err
}

// LockDevice logs the wrapped service's LockDevice.
func (c *Service) LockDevice(ctx context.Context, id api.DeviceId) error {
	done := start(ctx, "device.lock", "device_id", id)
	err := c.Service.LockDevice(ctx, id)
	done(err)
	return err
}

// UnlockDevice logs the wrapped service's UnlockDevice.
func (c *Service) UnlockDevice(ctx context.Context, id api.DeviceId) error {
	done := start(ctx, "device.unlock", "device_id", id)
	err := c.Service.UnlockDevice(ctx, id)
	done(err)
	return err
}

// RemoveDevice logs the wrapped service's RemoveDevice.
func (c *Service) RemoveDevice(ctx context.Context, id api.DeviceId) error {
	done := start(ctx, "device.delete", "device_id", id)
	err := c.Service.RemoveDevice(ctx, id)
	done(err)
	return err
}

// RollbackDevice logs the wrapped service's RollbackDevice.
func (c *Service) RollbackDevice(ctx context.Context, id api.DeviceId, since time.Time, digest string) (api.Rollback, error) {
	done := start(ctx, "device.rollback", "device_id", id)
	result, err := c.Service.RollbackDevice(ctx, id, since, digest)
	done(err)
	return result, err
}

// SetServerPassword logs the wrapped service's SetServerPassword.
func (c *Service) SetServerPassword(ctx context.Context, password string) error {
	done := start(ctx, "server.password")
	err := c.Service.SetServerPassword(ctx, password)
	done(err)
	return err
}
