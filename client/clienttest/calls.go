// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"io"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// calls is the only place the harness calls the client: one method per
// method of [client.Client], named alike, filling in the context, the
// scripted user and the progress channels. When the interface changes, this
// is what breaks; calls_test.go checks nothing is left out.
type calls struct{ km *Keymaster }

func (km *Keymaster) call() calls { return calls{km} }

func (c calls) Close() error { return c.km.c.Close(c.km.ctx) }

func (c calls) CreatePublicKey(k KeySpec) (client.PublicKey, error) {
	return c.createPublicKey(k.Line(), k.commentText(), k.description, k.expires)
}

// createPublicKey is also for raw lines no spec describes.
func (c calls) createPublicKey(line, comment, description string, expires time.Time) (client.PublicKey, error) {
	return c.km.c.CreatePublicKey(c.km.ctx, line, comment, description, expires)
}

func (c calls) GetPublicKey(id client.PublicKeyId) (client.PublicKey, error) {
	return c.km.c.GetPublicKey(c.km.ctx, id)
}

func (c calls) GetPublicKeys(ids ...client.PublicKeyId) ([]client.PublicKey, error) {
	return c.km.c.GetPublicKeys(c.km.ctx, ids...)
}

func (c calls) ListPublicKeys() ([]client.PublicKey, error) {
	return c.km.c.ListPublicKeys(c.km.ctx)
}

func (c calls) ListAccountKeys(id client.AccountId, expired bool) ([]client.PublicKey, error) {
	return c.km.c.ListAccountKeys(c.km.ctx, id, expired)
}

func (c calls) UpdatePublicKey(id client.PublicKeyId, k KeySpec) (client.PublicKey, error) {
	return c.km.c.UpdatePublicKey(c.km.ctx, id, k.commentText(), k.description, k.expires)
}

func (c calls) AddPublicKey(k client.NewPublicKey) (client.PublicKey, error) {
	return c.km.c.AddPublicKey(c.km.ctx, k)
}

func (c calls) EditPublicKey(id client.PublicKeyId, k KeySpec) (client.PublicKey, error) {
	return c.km.c.EditPublicKey(c.km.ctx, id, k.commentText(), k.description, k.expires, k.tags)
}

func (c calls) ChangeKeyTags(ids []client.PublicKeyId, add, remove []string) error {
	return c.km.c.ChangeKeyTags(c.km.ctx, ids, add, remove)
}

func (c calls) AddAccount(d client.AccountData) (client.Account, error) {
	return c.km.c.AddAccount(c.km.ctx, d)
}

func (c calls) EditAccount(id client.AccountId, d client.AccountData) (client.Account, error) {
	return c.km.c.EditAccount(c.km.ctx, id, d)
}

func (c calls) ChangeAccountTags(ids []client.AccountId, add, remove []string) error {
	return c.km.c.ChangeAccountTags(c.km.ctx, ids, add, remove)
}

func (c calls) SetAccountsActive(active bool, ids ...client.AccountId) error {
	return c.km.c.SetAccountsActive(c.km.ctx, active, ids...)
}

func (c calls) EditTag(name string, t client.Tag) error { return c.km.c.EditTag(c.km.ctx, name, t) }

func (c calls) MergeTags(others []string, keep string) error {
	return c.km.c.MergeTags(c.km.ctx, others, keep)
}

func (c calls) DeleteTags(names ...string) error {
	return c.km.c.DeleteTags(c.km.ctx, names...)
}

func (c calls) DeleteRules(ids ...client.RuleId) error {
	return c.km.c.DeleteRules(c.km.ctx, ids...)
}

func (c calls) ChangeRules(create []client.Rule, remove []client.RuleId) error {
	return c.km.c.ChangeRules(c.km.ctx, create, remove)
}

func (c calls) DeletePublicKeys(ids ...client.PublicKeyId) error {
	return c.km.c.DeletePublicKeys(c.km.ctx, ids...)
}

func (c calls) SetPublicKeyTags(id client.PublicKeyId, tags []string) error {
	return c.km.c.SetPublicKeyTags(c.km.ctx, id, tags)
}

func (c calls) CreateAccount(a AccountSpec, secret map[string]string) (client.Account, error) {
	return c.km.c.CreateAccount(c.km.ctx, a.user, a.host, a.port, a.description, a.connector, secret)
}

func (c calls) GetAccount(id client.AccountId) (client.Account, error) {
	return c.km.c.GetAccount(c.km.ctx, id)
}

func (c calls) GetAccounts(ids ...client.AccountId) ([]client.Account, error) {
	return c.km.c.GetAccounts(c.km.ctx, ids...)
}

func (c calls) ListAccounts() ([]client.Account, error) {
	return c.km.c.ListAccounts(c.km.ctx)
}

func (c calls) ListAccountsDirty() ([]client.Account, error) {
	return c.km.c.ListAccountsDirty(c.km.ctx)
}

func (c calls) ListKeyAccounts(id client.PublicKeyId, expired bool) ([]client.Account, error) {
	return c.km.c.ListKeyAccounts(c.km.ctx, id, expired)
}

func (c calls) ListAccountAccess(id client.AccountId) ([]client.Access, error) {
	return c.km.c.ListAccountAccess(c.km.ctx, id)
}

func (c calls) SetAccountTags(id client.AccountId, tags []string) error {
	return c.km.c.SetAccountTags(c.km.ctx, id, tags)
}

func (c calls) UpdateAccount(id client.AccountId, a AccountSpec, secret map[string]string) (client.Account, error) {
	return c.km.c.UpdateAccount(c.km.ctx, id, a.user, a.host, a.port, a.description, a.connector, secret)
}

func (c calls) SetAccountActive(id client.AccountId, active bool) (client.Account, error) {
	return c.km.c.SetAccountActive(c.km.ctx, id, active)
}

func (c calls) DeleteAccounts(ids ...client.AccountId) error {
	return c.km.c.DeleteAccounts(c.km.ctx, ids...)
}

func (c calls) IsAccountDirty(id client.AccountId) (bool, error) {
	return c.km.c.IsAccountDirty(c.km.ctx, id)
}

func (c calls) ListTags() ([]client.Tag, error) {
	return c.km.c.ListTags(c.km.ctx)
}

func (c calls) UpdateTag(name, color, description string) error {
	return c.km.c.UpdateTag(c.km.ctx, name, color, description)
}

func (c calls) RenameTag(oldName, newName string) error {
	return c.km.c.RenameTag(c.km.ctx, oldName, newName)
}

func (c calls) CreateRule(rule client.Rule) (client.Rule, error) {
	return c.km.c.CreateRule(c.km.ctx, rule)
}

func (c calls) ListRules(expired bool) ([]client.Rule, error) {
	return c.km.c.ListRules(c.km.ctx, expired)
}

func (c calls) UpdateRule(id client.RuleId, until time.Time) (client.Rule, error) {
	return c.km.c.UpdateRule(c.km.ctx, id, until)
}

func (c calls) DeleteRule(id client.RuleId) error {
	return c.km.c.DeleteRule(c.km.ctx, id)
}

func (c calls) DeployAccount(id client.AccountId) (*ProgressLog, error) {
	return collectAccount(id, func(p chan<- client.ProgressAccount) error {
		return c.km.c.DeployAccount(c.km.ctx, c.km.answers, p, id)
	})
}

func (c calls) DeployAccounts(ids ...client.AccountId) (*ProgressLog, error) {
	return collectAccounts(func(p chan<- client.ProgressAccounts) error {
		return c.km.c.DeployAccounts(c.km.ctx, c.km.answers, p, ids...)
	})
}

func (c calls) VerifyAccount(id client.AccountId) (*ProgressLog, error) {
	return collectAccount(id, func(p chan<- client.ProgressAccount) error {
		return c.km.c.VerifyAccount(c.km.ctx, c.km.answers, p, id)
	})
}

func (c calls) VerifyAccounts(ids ...client.AccountId) (*ProgressLog, error) {
	return collectAccounts(func(p chan<- client.ProgressAccounts) error {
		return c.km.c.VerifyAccounts(c.km.ctx, c.km.answers, p, ids...)
	})
}

func (c calls) CompareAccounts(ids ...client.AccountId) (differences []client.Difference, log *ProgressLog, err error) {
	log, err = collectAccounts(func(p chan<- client.ProgressAccounts) error {
		var err error
		differences, err = c.km.c.CompareAccounts(c.km.ctx, c.km.answers, p, ids...)
		return err
	})
	return differences, log, err
}

func (c calls) ListAuditLogs(after client.AuditLogId, limit int) ([]client.AuditLog, error) {
	return c.km.c.ListAuditLogs(c.km.ctx, after, limit)
}

func (c calls) ListConnectorKeys() ([]string, error) {
	return c.km.c.ListConnectorKeys(c.km.ctx)
}

func (c calls) AccountHostInfo(id client.AccountId) ([]client.HostInfo, error) {
	return c.km.c.AccountHostInfo(c.km.ctx, id)
}

func (c calls) ListServers() ([]client.Server, error) {
	return c.km.c.ListServers(c.km.ctx)
}

func (c calls) ListAccountHealth() ([]client.AccountHealth, error) {
	return c.km.c.ListAccountHealth(c.km.ctx)
}

func (c calls) ConnectorSecretFields(connectorKey string) ([]client.SecretField, error) {
	return c.km.c.ConnectorSecretFields(c.km.ctx, connectorKey)
}

func (c calls) NewBootstrapKey(connectorKey string) (client.BootstrapKey, error) {
	return c.km.c.NewBootstrapKey(c.km.ctx, connectorKey)
}

func (c calls) InspectHost(a AccountSpec, credentials *client.BootstrapCredentials) (client.HostInspection, *ProgressLog, error) {
	var inspection client.HostInspection
	log, err := collectAccount(0, func(p chan<- client.ProgressAccount) error {
		var err error
		inspection, err = c.km.c.InspectHost(c.km.ctx, c.km.answers, p, a.connector, a.host, a.port, a.user, credentials)
		return err
	})
	return inspection, log, err
}

func (c calls) OnboardAccount(id client.OnboardingId, description string, tags []string, selected []int) (client.Account, *ProgressLog, error) {
	var account client.Account
	log, err := collectAccount(0, func(p chan<- client.ProgressAccount) error {
		var err error
		account, err = c.km.c.OnboardAccount(c.km.ctx, p, id, description, tags, selected)
		return err
	})
	return account, log, err
}

func (c calls) CancelOnboarding(id client.OnboardingId) { c.km.c.CancelOnboarding(c.km.ctx, id) }

func (c calls) DecommissionAccount(id client.AccountId, force bool) (*ProgressLog, error) {
	return collectAccount(id, func(p chan<- client.ProgressAccount) error {
		return c.km.c.DecommissionAccount(c.km.ctx, c.km.answers, p, id, force)
	})
}

func (c calls) RotateAccountKey(id client.AccountId, keyType string) (*ProgressLog, error) {
	return collectAccount(id, func(p chan<- client.ProgressAccount) error {
		return c.km.c.RotateAccountKey(c.km.ctx, c.km.answers, p, id, keyType)
	})
}

func (c calls) RotateAccountKeys(keyType string, ids ...client.AccountId) (*ProgressLog, error) {
	return collectAccounts(func(p chan<- client.ProgressAccounts) error {
		return c.km.c.RotateAccountKeys(c.km.ctx, c.km.answers, p, keyType, ids...)
	})
}

func (c calls) ProbeOnboarding(id client.OnboardingId) (client.OnboardingProbe, *ProgressLog, error) {
	var info client.OnboardingProbe
	log, err := collectAccount(0, func(p chan<- client.ProgressAccount) error {
		var err error
		info, err = c.km.c.ProbeOnboarding(c.km.ctx, c.km.answers, p, id)
		return err
	})
	return info, log, err
}

func (c calls) ProbeAccount(id client.AccountId) ([]client.HostInfo, *ProgressLog, error) {
	var info []client.HostInfo
	log, err := collectAccount(id, func(p chan<- client.ProgressAccount) error {
		var err error
		info, err = c.km.c.ProbeAccount(c.km.ctx, c.km.answers, p, id)
		return err
	})
	return info, log, err
}

func (c calls) CreateAccountTransfer(id client.AccountId, ttl time.Duration, w io.Writer) (*ProgressLog, error) {
	return collectAccount(id, func(p chan<- client.ProgressAccount) error {
		return c.km.c.CreateAccountTransfer(c.km.ctx, c.km.answers, p, id, ttl, w)
	})
}

func (c calls) ExportData(w io.Writer, opts client.ExportOptions) error {
	return c.km.c.ExportData(c.km.ctx, w, opts)
}

func (c calls) ImportData(r io.Reader) error {
	return c.km.c.ImportData(c.km.ctx, r)
}

func (c calls) MaintainDatabase() error {
	return c.km.c.MaintainDatabase(c.km.ctx)
}

func (c calls) LeaseRecord(r client.Record) (client.LeaseId, error) {
	return c.km.c.LeaseRecord(c.km.ctx, r)
}

func (c calls) RenewLease(id client.LeaseId) error { return c.km.c.RenewLease(c.km.ctx, id) }

func (c calls) ReleaseLease(id client.LeaseId) { c.km.c.ReleaseLease(c.km.ctx, id) }

func (c calls) ServerFingerprint() (string, error) { return c.km.c.ServerFingerprint(c.km.ctx) }

func (c calls) ListDevices() ([]client.Device, error) { return c.km.c.ListDevices(c.km.ctx) }

func (c calls) AddDevice(name, key string) (client.Device, error) {
	return c.km.c.AddDevice(c.km.ctx, name, key)
}

func (c calls) LockDevice(id client.DeviceId) error   { return c.km.c.LockDevice(c.km.ctx, id) }
func (c calls) UnlockDevice(id client.DeviceId) error { return c.km.c.UnlockDevice(c.km.ctx, id) }

func (c calls) RemoveDevice(id client.DeviceId) error { return c.km.c.RemoveDevice(c.km.ctx, id) }

func (c calls) ListDeviceAuditLogs(id client.DeviceId, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
	return c.km.c.ListDeviceAuditLogs(c.km.ctx, id, after, limit)
}

func (c calls) DeviceActivity(id client.DeviceId, from time.Time) (client.DeviceActivity, error) {
	return c.km.c.DeviceActivity(c.km.ctx, id, from)
}

func (c calls) PreviewRollback(id client.DeviceId, since time.Time) (client.Rollback, error) {
	return c.km.c.PreviewRollback(c.km.ctx, id, since)
}

func (c calls) RollbackDevice(id client.DeviceId, since time.Time, digest string) (client.Rollback, error) {
	return c.km.c.RollbackDevice(c.km.ctx, id, since, digest)
}

func (c calls) SetServerPassword(password string) error {
	return c.km.c.SetServerPassword(c.km.ctx, password)
}
