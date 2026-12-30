// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package guard

import (
	"context"
	"io"
	"time"

	"github.com/toeirei/keymaster/v2/api"
)

func records[T ~int](kind api.RecordKind, ids []T) []api.Record {
	rs := make([]api.Record, len(ids))
	for i, id := range ids {
		rs[i] = api.Record{Kind: kind, Id: int(id)}
	}
	return rs
}

func keyRecords(ids ...api.PublicKeyId) []api.Record   { return records(api.PublicKeyRecord, ids) }
func accountRecords(ids ...api.AccountId) []api.Record { return records(api.AccountRecord, ids) }
func ruleRecords(ids ...api.RuleId) []api.Record       { return records(api.RuleRecord, ids) }

func tagRecord(name string) api.Record { return api.Record{Kind: api.TagRecord, Name: name} }

// editedTag is what EditTag changes: a rename reaches every key, account and
// rule with the tag, and an open editor would bring the old name back.
func editedTag(name string, t api.Tag) api.Record {
	if normalized(tagRecord(name)) != normalized(tagRecord(t.Name)) {
		return anyRecord
	}
	return tagRecord(name)
}

// CreatePublicKey is refused while an operation runs.
func (s *Service) CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (api.PublicKey, error) {
	done, err := s.write(ctx)
	if err != nil {
		return api.PublicKey{}, err
	}
	defer done()
	return s.Service.CreatePublicKey(ctx, key, comment, description, expiresAt)
}

// UpdatePublicKey is refused while others edit what it changes.
func (s *Service) UpdatePublicKey(ctx context.Context, id api.PublicKeyId, comment string, description string, expiresAt time.Time) (api.PublicKey, error) {
	done, err := s.write(ctx, keyRecords(id)...)
	if err != nil {
		return api.PublicKey{}, err
	}
	defer done()
	return s.Service.UpdatePublicKey(ctx, id, comment, description, expiresAt)
}

// DeletePublicKeys is refused while others edit what it changes.
func (s *Service) DeletePublicKeys(ctx context.Context, ids ...api.PublicKeyId) error {
	done, err := s.write(ctx, keyRecords(ids...)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.DeletePublicKeys(ctx, ids...)
}

// SetPublicKeyTags is refused while others edit what it changes.
func (s *Service) SetPublicKeyTags(ctx context.Context, id api.PublicKeyId, tags []string) error {
	done, err := s.write(ctx, keyRecords(id)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.SetPublicKeyTags(ctx, id, tags)
}

// AddPublicKey is refused while an operation runs.
func (s *Service) AddPublicKey(ctx context.Context, k api.NewPublicKey) (api.PublicKey, error) {
	done, err := s.write(ctx)
	if err != nil {
		return api.PublicKey{}, err
	}
	defer done()
	return s.Service.AddPublicKey(ctx, k)
}

// EditPublicKey is refused while others edit what it changes.
func (s *Service) EditPublicKey(ctx context.Context, id api.PublicKeyId, comment string, description string, expiresAt time.Time, tags []string) (api.PublicKey, error) {
	done, err := s.write(ctx, keyRecords(id)...)
	if err != nil {
		return api.PublicKey{}, err
	}
	defer done()
	return s.Service.EditPublicKey(ctx, id, comment, description, expiresAt, tags)
}

// ChangeKeyTags is refused while others edit what it changes.
func (s *Service) ChangeKeyTags(ctx context.Context, ids []api.PublicKeyId, add []string, remove []string) error {
	done, err := s.write(ctx, keyRecords(ids...)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.ChangeKeyTags(ctx, ids, add, remove)
}

// CreateAccount is refused while an operation runs.
func (s *Service) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (api.Account, error) {
	done, err := s.write(ctx)
	if err != nil {
		return api.Account{}, err
	}
	defer done()
	return s.Service.CreateAccount(ctx, username, host, port, description, connectorKey, connectorSecret)
}

// SetAccountTags is refused while others edit what it changes.
func (s *Service) SetAccountTags(ctx context.Context, id api.AccountId, tags []string) error {
	done, err := s.write(ctx, accountRecords(id)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.SetAccountTags(ctx, id, tags)
}

// ChangeAccountTags is refused while others edit what it changes.
func (s *Service) ChangeAccountTags(ctx context.Context, ids []api.AccountId, add []string, remove []string) error {
	done, err := s.write(ctx, accountRecords(ids...)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.ChangeAccountTags(ctx, ids, add, remove)
}

// AddAccount is refused while an operation runs.
func (s *Service) AddAccount(ctx context.Context, d api.AccountData) (api.Account, error) {
	done, err := s.write(ctx)
	if err != nil {
		return api.Account{}, err
	}
	defer done()
	return s.Service.AddAccount(ctx, d)
}

// EditAccount is refused while others edit what it changes.
func (s *Service) EditAccount(ctx context.Context, id api.AccountId, d api.AccountData) (api.Account, error) {
	done, err := s.write(ctx, accountRecords(id)...)
	if err != nil {
		return api.Account{}, err
	}
	defer done()
	return s.Service.EditAccount(ctx, id, d)
}

// UpdateAccount is refused while others edit what it changes.
func (s *Service) UpdateAccount(ctx context.Context, id api.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (api.Account, error) {
	done, err := s.write(ctx, accountRecords(id)...)
	if err != nil {
		return api.Account{}, err
	}
	defer done()
	return s.Service.UpdateAccount(ctx, id, username, host, port, description, connectorKey, connectorSecret)
}

// SetAccountActive is refused while others edit what it changes.
func (s *Service) SetAccountActive(ctx context.Context, id api.AccountId, active bool) (api.Account, error) {
	done, err := s.write(ctx, accountRecords(id)...)
	if err != nil {
		return api.Account{}, err
	}
	defer done()
	return s.Service.SetAccountActive(ctx, id, active)
}

// SetAccountsActive is refused while others edit what it changes.
func (s *Service) SetAccountsActive(ctx context.Context, active bool, ids ...api.AccountId) error {
	done, err := s.write(ctx, accountRecords(ids...)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.SetAccountsActive(ctx, active, ids...)
}

// DeleteAccounts is refused while others edit what it changes.
func (s *Service) DeleteAccounts(ctx context.Context, ids ...api.AccountId) error {
	done, err := s.write(ctx, accountRecords(ids...)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.DeleteAccounts(ctx, ids...)
}

// UpdateTag is refused while others edit what it changes.
func (s *Service) UpdateTag(ctx context.Context, name string, color string, description string) error {
	done, err := s.write(ctx, tagRecord(name))
	if err != nil {
		return err
	}
	defer done()
	return s.Service.UpdateTag(ctx, name, color, description)
}

// RenameTag is refused while others edit what it changes.
func (s *Service) RenameTag(ctx context.Context, oldName string, newName string) error {
	done, err := s.write(ctx, anyRecord)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.RenameTag(ctx, oldName, newName)
}

// EditTag is refused while others edit what it changes.
func (s *Service) EditTag(ctx context.Context, name string, t api.Tag) error {
	done, err := s.write(ctx, editedTag(name, t))
	if err != nil {
		return err
	}
	defer done()
	return s.Service.EditTag(ctx, name, t)
}

// MergeTags is refused while others edit what it changes.
func (s *Service) MergeTags(ctx context.Context, others []string, keep string) error {
	done, err := s.write(ctx, anyRecord)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.MergeTags(ctx, others, keep)
}

// DeleteTags is refused while others edit what it changes.
func (s *Service) DeleteTags(ctx context.Context, names ...string) error {
	done, err := s.write(ctx, anyRecord)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.DeleteTags(ctx, names...)
}

// CreateRule is refused while an operation runs.
func (s *Service) CreateRule(ctx context.Context, rule api.Rule) (api.Rule, error) {
	done, err := s.write(ctx)
	if err != nil {
		return api.Rule{}, err
	}
	defer done()
	return s.Service.CreateRule(ctx, rule)
}

// UpdateRule is refused while others edit what it changes.
func (s *Service) UpdateRule(ctx context.Context, id api.RuleId, expiresAt time.Time) (api.Rule, error) {
	done, err := s.write(ctx, ruleRecords(id)...)
	if err != nil {
		return api.Rule{}, err
	}
	defer done()
	return s.Service.UpdateRule(ctx, id, expiresAt)
}

// DeleteRule is refused while others edit what it changes.
func (s *Service) DeleteRule(ctx context.Context, id api.RuleId) error {
	done, err := s.write(ctx, ruleRecords(id)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.DeleteRule(ctx, id)
}

// DeleteRules is refused while others edit what it changes.
func (s *Service) DeleteRules(ctx context.Context, ids ...api.RuleId) error {
	done, err := s.write(ctx, ruleRecords(ids...)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.DeleteRules(ctx, ids...)
}

// ChangeRules is refused while others edit what it changes.
func (s *Service) ChangeRules(ctx context.Context, create []api.Rule, remove []api.RuleId) error {
	done, err := s.write(ctx, ruleRecords(remove...)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.ChangeRules(ctx, create, remove)
}

// DeployAccount makes the database read-only while it runs.
func (s *Service) DeployAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DeployProgressAccount, accountId api.AccountId) error {
	done, err := s.operate(ctx, "operation.deploy")
	if err != nil {
		return err
	}
	defer done()
	return s.Service.DeployAccount(ctx, userRequester, progress, accountId)
}

// DeployAccounts makes the database read-only while it runs.
func (s *Service) DeployAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DeployProgressAccounts, accountIds ...api.AccountId) error {
	done, err := s.operate(ctx, "operation.deploy")
	if err != nil {
		return err
	}
	defer done()
	return s.Service.DeployAccounts(ctx, userRequester, progress, accountIds...)
}

// VerifyAccount makes the database read-only while it runs.
func (s *Service) VerifyAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccount, accountId api.AccountId) error {
	done, err := s.operate(ctx, "operation.verify")
	if err != nil {
		return err
	}
	defer done()
	return s.Service.VerifyAccount(ctx, userRequester, progress, accountId)
}

// VerifyAccounts makes the database read-only while it runs.
func (s *Service) VerifyAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccounts, accountIds ...api.AccountId) error {
	done, err := s.operate(ctx, "operation.verify")
	if err != nil {
		return err
	}
	defer done()
	return s.Service.VerifyAccounts(ctx, userRequester, progress, accountIds...)
}

// CompareAccounts makes the database read-only while it runs.
func (s *Service) CompareAccounts(ctx context.Context, userRequester api.UserRequester, progress chan<- api.VerifyProgressAccounts, accountIds ...api.AccountId) ([]api.Difference, error) {
	done, err := s.operate(ctx, "operation.verify")
	if err != nil {
		return nil, err
	}
	defer done()
	return s.Service.CompareAccounts(ctx, userRequester, progress, accountIds...)
}

// InspectHost makes the database read-only while it runs, not while the host
// waits to be onboarded.
func (s *Service) InspectHost(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, connectorKey string, host string, port int, username string, credentials *api.BootstrapCredentials) (api.HostInspection, error) {
	done, err := s.operate(ctx, "operation.inspect")
	if err != nil {
		credentials.Zero()
		return api.HostInspection{}, err
	}
	defer done()
	return s.Service.InspectHost(ctx, userRequester, progress, connectorKey, host, port, username, credentials)
}

// ProbeOnboarding makes the database read-only while it runs.
func (s *Service) ProbeOnboarding(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.OnboardingId) (api.OnboardingProbe, error) {
	done, err := s.operate(ctx, "operation.probe")
	if err != nil {
		return api.OnboardingProbe{}, err
	}
	defer done()
	return s.Service.ProbeOnboarding(ctx, userRequester, progress, id)
}

// OnboardAccount makes the database read-only while it runs.
func (s *Service) OnboardAccount(ctx context.Context, progress chan<- api.ProgressAccount, id api.OnboardingId, description string, tags []string, selectedKeys []int) (api.Account, error) {
	done, err := s.operate(ctx, "operation.onboard")
	if err != nil {
		return api.Account{}, err
	}
	defer done()
	return s.Service.OnboardAccount(ctx, progress, id, description, tags, selectedKeys)
}

// DecommissionAccount makes the database read-only while it runs.
func (s *Service) DecommissionAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.DecommissionProgressAccount, id api.AccountId, force bool) error {
	done, err := s.operate(ctx, "operation.decommission", accountRecords(id)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.DecommissionAccount(ctx, userRequester, progress, id, force)
}

// RotateAccountKey makes the database read-only while it runs.
func (s *Service) RotateAccountKey(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.AccountId, keyType string) error {
	done, err := s.operate(ctx, "operation.rotate", accountRecords(id)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.RotateAccountKey(ctx, userRequester, progress, id, keyType)
}

// RotateAccountKeys makes the database read-only while it runs.
func (s *Service) RotateAccountKeys(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccounts, keyType string, ids ...api.AccountId) error {
	done, err := s.operate(ctx, "operation.rotate", accountRecords(ids...)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.RotateAccountKeys(ctx, userRequester, progress, keyType, ids...)
}

// ProbeAccount makes the database read-only while it runs.
func (s *Service) ProbeAccount(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.AccountId) ([]api.HostInfo, error) {
	done, err := s.operate(ctx, "operation.probe")
	if err != nil {
		return nil, err
	}
	defer done()
	return s.Service.ProbeAccount(ctx, userRequester, progress, id)
}

// CreateAccountTransfer makes the database read-only while it runs.
func (s *Service) CreateAccountTransfer(ctx context.Context, userRequester api.UserRequester, progress chan<- api.ProgressAccount, id api.AccountId, ttl time.Duration, w io.Writer) error {
	done, err := s.operate(ctx, "operation.transfer", accountRecords(id)...)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.CreateAccountTransfer(ctx, userRequester, progress, id, ttl, w)
}

// ImportData makes the database read-only while it runs.
func (s *Service) ImportData(ctx context.Context, r io.Reader) error {
	done, err := s.operate(ctx, "operation.import", anyRecord)
	if err != nil {
		return err
	}
	defer done()
	return s.Service.ImportData(ctx, r)
}

// RollbackDevice is refused while others edit, as it may change any record.
func (s *Service) RollbackDevice(ctx context.Context, id api.DeviceId, since time.Time, digest string) (api.Rollback, error) {
	done, err := s.write(ctx, anyRecord)
	if err != nil {
		return api.Rollback{}, err
	}
	defer done()
	return s.Service.RollbackDevice(ctx, id, since, digest)
}

// MaintainDatabase makes the database read-only while it runs.
func (s *Service) MaintainDatabase(ctx context.Context) error {
	done, err := s.operate(ctx, "operation.maintain")
	if err != nil {
		return err
	}
	defer done()
	return s.Service.MaintainDatabase(ctx)
}
