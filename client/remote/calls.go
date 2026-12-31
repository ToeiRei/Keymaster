// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package remote

import (
	"context"
	"io"
	"time"

	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
	"google.golang.org/protobuf/types/known/durationpb"
)

// The calls below are those of [client.Client], documented there.

// each converts a list unless there is an error.
func each[A, B any](in []A, err error, convert func(A) B) ([]B, error) {
	if err != nil {
		return nil, err
	}
	return rpc.Each(in, convert), nil
}

// one converts a record unless there is an error.
func one[A, B any](in *A, err error, convert func(*A) B) (b B, _ error) {
	if err != nil {
		return b, err
	}
	return convert(in), nil
}

// --- Public keys ---

func (c *Client) CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	r, err := call(ctx, c, c.rpc.CreatePublicKey, &pb.CreatePublicKeyRequest{Key: key, Comment: comment, Description: description, ExpiresAt: rpc.FromTime(expiresAt)})
	return one(r, err, rpc.ToPublicKey)
}

func (c *Client) GetPublicKey(ctx context.Context, id client.PublicKeyId) (client.PublicKey, error) {
	r, err := call(ctx, c, c.rpc.GetPublicKey, &pb.GetPublicKeyRequest{Id: int64(id)})
	return one(r, err, rpc.ToPublicKey)
}

func (c *Client) GetPublicKeys(ctx context.Context, ids ...client.PublicKeyId) ([]client.PublicKey, error) {
	r, err := call(ctx, c, c.rpc.GetPublicKeys, &pb.GetPublicKeysRequest{Ids: rpc.FromIds(ids)})
	return each(r.GetKeys(), err, rpc.ToPublicKey)
}

func (c *Client) ListPublicKeys(ctx context.Context) ([]client.PublicKey, error) {
	r, err := call(ctx, c, c.rpc.ListPublicKeys, &pb.ListPublicKeysRequest{})
	return each(r.GetKeys(), err, rpc.ToPublicKey)
}

func (c *Client) ListAccountKeys(ctx context.Context, accountId client.AccountId, expired bool) ([]client.PublicKey, error) {
	r, err := call(ctx, c, c.rpc.ListAccountKeys, &pb.ListAccountKeysRequest{AccountId: int64(accountId), Expired: expired})
	return each(r.GetKeys(), err, rpc.ToPublicKey)
}

func (c *Client) UpdatePublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	r, err := call(ctx, c, c.rpc.UpdatePublicKey, &pb.UpdatePublicKeyRequest{Id: int64(id), Comment: comment, Description: description, ExpiresAt: rpc.FromTime(expiresAt)})
	return one(r, err, rpc.ToPublicKey)
}

func (c *Client) DeletePublicKeys(ctx context.Context, ids ...client.PublicKeyId) error {
	_, err := call(ctx, c, c.rpc.DeletePublicKeys, &pb.DeletePublicKeysRequest{Ids: rpc.FromIds(ids)})
	return err
}

func (c *Client) SetPublicKeyTags(ctx context.Context, id client.PublicKeyId, tags []string) error {
	_, err := call(ctx, c, c.rpc.SetPublicKeyTags, &pb.SetPublicKeyTagsRequest{Id: int64(id), Tags: tags})
	return err
}

func (c *Client) AddPublicKey(ctx context.Context, k client.NewPublicKey) (client.PublicKey, error) {
	r, err := call(ctx, c, c.rpc.AddPublicKey, &pb.AddPublicKeyRequest{
		Algorithm: k.Algorithm, Data: k.Data, Comment: k.Comment, Description: k.Description, ExpiresAt: rpc.FromTime(k.ExpiresAt), Tags: k.Tags, AllAccounts: k.AllAccounts,
	})
	return one(r, err, rpc.ToPublicKey)
}

func (c *Client) EditPublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time, tags []string) (client.PublicKey, error) {
	r, err := call(ctx, c, c.rpc.EditPublicKey, &pb.EditPublicKeyRequest{Id: int64(id), Comment: comment, Description: description, ExpiresAt: rpc.FromTime(expiresAt), Tags: tags})
	return one(r, err, rpc.ToPublicKey)
}

func (c *Client) ChangeKeyTags(ctx context.Context, ids []client.PublicKeyId, add []string, remove []string) error {
	_, err := call(ctx, c, c.rpc.ChangeKeyTags, &pb.ChangeKeyTagsRequest{Ids: rpc.FromIds(ids), Add: add, Remove: remove})
	return err
}

// --- Accounts ---

func (c *Client) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	r, err := call(ctx, c, c.rpc.CreateAccount, &pb.CreateAccountRequest{Username: username, Host: host, Port: int64(port), Description: description, Connector: connectorKey, Secret: connectorSecret})
	return one(r, err, rpc.ToAccount)
}

func (c *Client) GetAccount(ctx context.Context, id client.AccountId) (client.Account, error) {
	r, err := call(ctx, c, c.rpc.GetAccount, &pb.GetAccountRequest{Id: int64(id)})
	return one(r, err, rpc.ToAccount)
}

func (c *Client) GetAccounts(ctx context.Context, ids ...client.AccountId) ([]client.Account, error) {
	r, err := call(ctx, c, c.rpc.GetAccounts, &pb.GetAccountsRequest{Ids: rpc.FromIds(ids)})
	return each(r.GetAccounts(), err, rpc.ToAccount)
}

func (c *Client) ListAccounts(ctx context.Context) ([]client.Account, error) {
	r, err := call(ctx, c, c.rpc.ListAccounts, &pb.ListAccountsRequest{})
	return each(r.GetAccounts(), err, rpc.ToAccount)
}

func (c *Client) ListAccountsDirty(ctx context.Context) ([]client.Account, error) {
	r, err := call(ctx, c, c.rpc.ListAccountsDirty, &pb.ListAccountsDirtyRequest{})
	return each(r.GetAccounts(), err, rpc.ToAccount)
}

func (c *Client) ListKeyAccounts(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Account, error) {
	r, err := call(ctx, c, c.rpc.ListKeyAccounts, &pb.ListKeyAccountsRequest{PublicKeyId: int64(publicKeyId), Expired: expired})
	return each(r.GetAccounts(), err, rpc.ToAccount)
}

func (c *Client) ListAccountAccess(ctx context.Context, accountId client.AccountId) ([]client.Access, error) {
	r, err := call(ctx, c, c.rpc.ListAccountAccess, &pb.ListAccountAccessRequest{AccountId: int64(accountId)})
	return each(r.GetAccess(), err, rpc.ToAccess)
}

func (c *Client) AccountHostInfo(ctx context.Context, id client.AccountId) ([]client.HostInfo, error) {
	r, err := call(ctx, c, c.rpc.AccountHostInfo, &pb.AccountHostInfoRequest{Id: int64(id)})
	return each(r.GetInfos(), err, rpc.ToHostInfo)
}

func (c *Client) ListServers(ctx context.Context) ([]client.Server, error) {
	r, err := call(ctx, c, c.rpc.ListServers, &pb.ListServersRequest{})
	return each(r.GetServers(), err, rpc.ToServer)
}

func (c *Client) ListAccountHealth(ctx context.Context) ([]client.AccountHealth, error) {
	r, err := call(ctx, c, c.rpc.ListAccountHealth, &pb.ListAccountHealthRequest{})
	return each(r.GetHealth(), err, rpc.ToAccountHealth)
}

func (c *Client) SetAccountTags(ctx context.Context, id client.AccountId, tags []string) error {
	_, err := call(ctx, c, c.rpc.SetAccountTags, &pb.SetAccountTagsRequest{Id: int64(id), Tags: tags})
	return err
}

func (c *Client) ChangeAccountTags(ctx context.Context, ids []client.AccountId, add []string, remove []string) error {
	_, err := call(ctx, c, c.rpc.ChangeAccountTags, &pb.ChangeAccountTagsRequest{Ids: rpc.FromIds(ids), Add: add, Remove: remove})
	return err
}

func (c *Client) AddAccount(ctx context.Context, d client.AccountData) (client.Account, error) {
	r, err := call(ctx, c, c.rpc.AddAccount, &pb.AddAccountRequest{Data: rpc.FromAccountData(d)})
	return one(r, err, rpc.ToAccount)
}

func (c *Client) EditAccount(ctx context.Context, id client.AccountId, d client.AccountData) (client.Account, error) {
	r, err := call(ctx, c, c.rpc.EditAccount, &pb.EditAccountRequest{Id: int64(id), Data: rpc.FromAccountData(d)})
	return one(r, err, rpc.ToAccount)
}

func (c *Client) UpdateAccount(ctx context.Context, id client.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	r, err := call(ctx, c, c.rpc.UpdateAccount, &pb.UpdateAccountRequest{Id: int64(id), Username: username, Host: host, Port: int64(port), Description: description, Connector: connectorKey, Secret: connectorSecret})
	return one(r, err, rpc.ToAccount)
}

func (c *Client) SetAccountActive(ctx context.Context, id client.AccountId, active bool) (client.Account, error) {
	r, err := call(ctx, c, c.rpc.SetAccountActive, &pb.SetAccountActiveRequest{Id: int64(id), Active: active})
	return one(r, err, rpc.ToAccount)
}

func (c *Client) SetAccountsActive(ctx context.Context, active bool, ids ...client.AccountId) error {
	_, err := call(ctx, c, c.rpc.SetAccountsActive, &pb.SetAccountsActiveRequest{Active: active, Ids: rpc.FromIds(ids)})
	return err
}

func (c *Client) DeleteAccounts(ctx context.Context, ids ...client.AccountId) error {
	_, err := call(ctx, c, c.rpc.DeleteAccounts, &pb.DeleteAccountsRequest{Ids: rpc.FromIds(ids)})
	return err
}

func (c *Client) IsAccountDirty(ctx context.Context, id client.AccountId) (bool, error) {
	r, err := call(ctx, c, c.rpc.IsAccountDirty, &pb.IsAccountDirtyRequest{Id: int64(id)})
	return r.GetDirty(), err
}

// --- Tags and rules ---

func (c *Client) ListTags(ctx context.Context) ([]client.Tag, error) {
	r, err := call(ctx, c, c.rpc.ListTags, &pb.ListTagsRequest{})
	return each(r.GetTags(), err, rpc.ToTag)
}

func (c *Client) UpdateTag(ctx context.Context, name string, color string, description string) error {
	_, err := call(ctx, c, c.rpc.UpdateTag, &pb.UpdateTagRequest{Name: name, Color: color, Description: description})
	return err
}

func (c *Client) RenameTag(ctx context.Context, oldName string, newName string) error {
	_, err := call(ctx, c, c.rpc.RenameTag, &pb.RenameTagRequest{OldName: oldName, NewName: newName})
	return err
}

func (c *Client) EditTag(ctx context.Context, name string, t client.Tag) error {
	_, err := call(ctx, c, c.rpc.EditTag, &pb.EditTagRequest{Name: name, Tag: rpc.FromTag(t)})
	return err
}

func (c *Client) MergeTags(ctx context.Context, others []string, keep string) error {
	_, err := call(ctx, c, c.rpc.MergeTags, &pb.MergeTagsRequest{Others: others, Keep: keep})
	return err
}

func (c *Client) DeleteTags(ctx context.Context, names ...string) error {
	_, err := call(ctx, c, c.rpc.DeleteTags, &pb.DeleteTagsRequest{Names: names})
	return err
}

func (c *Client) CreateRule(ctx context.Context, rule client.Rule) (client.Rule, error) {
	r, err := call(ctx, c, c.rpc.CreateRule, &pb.CreateRuleRequest{Rule: rpc.FromRule(rule)})
	return one(r, err, rpc.ToRule)
}

func (c *Client) ListRules(ctx context.Context, expired bool) ([]client.Rule, error) {
	r, err := call(ctx, c, c.rpc.ListRules, &pb.ListRulesRequest{Expired: expired})
	return each(r.GetRules(), err, rpc.ToRule)
}

func (c *Client) UpdateRule(ctx context.Context, id client.RuleId, expiresAt time.Time) (client.Rule, error) {
	r, err := call(ctx, c, c.rpc.UpdateRule, &pb.UpdateRuleRequest{Id: int64(id), ExpiresAt: rpc.FromTime(expiresAt)})
	return one(r, err, rpc.ToRule)
}

func (c *Client) DeleteRule(ctx context.Context, id client.RuleId) error {
	_, err := call(ctx, c, c.rpc.DeleteRule, &pb.DeleteRuleRequest{Id: int64(id)})
	return err
}

func (c *Client) DeleteRules(ctx context.Context, ids ...client.RuleId) error {
	_, err := call(ctx, c, c.rpc.DeleteRules, &pb.DeleteRulesRequest{Ids: rpc.FromIds(ids)})
	return err
}

func (c *Client) ChangeRules(ctx context.Context, create []client.Rule, remove []client.RuleId) error {
	_, err := call(ctx, c, c.rpc.ChangeRules, &pb.ChangeRulesRequest{Create: rpc.Each(create, rpc.FromRule), Remove: rpc.FromIds(remove)})
	return err
}

// --- Leases ---

func (c *Client) LeaseRecord(ctx context.Context, record client.Record) (client.LeaseId, error) {
	r, err := call(ctx, c, c.rpc.LeaseRecord, rpc.FromRecord(record))
	return client.LeaseId(r.GetId()), err
}

func (c *Client) RenewLease(ctx context.Context, id client.LeaseId) error {
	_, err := call(ctx, c, c.rpc.RenewLease, &pb.RenewLeaseRequest{Id: int64(id)})
	return err
}

func (c *Client) ReleaseLease(ctx context.Context, id client.LeaseId) {
	// if the server does not hear, the lease ends by itself
	_, _ = call(ctx, c, c.rpc.ReleaseLease, &pb.ReleaseLeaseRequest{Id: int64(id)})
}

// --- Other ---

func (c *Client) ListAuditLogs(ctx context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
	r, err := call(ctx, c, c.rpc.ListAuditLogs, &pb.ListAuditLogsRequest{After: int64(after), Limit: int64(limit)})
	return each(r.GetEntries(), err, rpc.ToAuditLog)
}

func (c *Client) ListConnectorKeys(ctx context.Context) ([]string, error) {
	r, err := call(ctx, c, c.rpc.ListConnectorKeys, &pb.ListConnectorKeysRequest{})
	return r.GetKeys(), err
}

func (c *Client) ConnectorSecretFields(ctx context.Context, connectorKey string) ([]client.SecretField, error) {
	r, err := call(ctx, c, c.rpc.ConnectorSecretFields, &pb.ConnectorSecretFieldsRequest{Connector: connectorKey})
	return each(r.GetFields(), err, rpc.ToSecretField)
}

func (c *Client) NewBootstrapKey(ctx context.Context, connectorKey string) (client.BootstrapKey, error) {
	r, err := call(ctx, c, c.rpc.NewBootstrapKey, &pb.NewBootstrapKeyRequest{Connector: connectorKey})
	return client.BootstrapKey{PrivateKey: r.GetPrivateKey(), AuthorizedKey: r.GetAuthorizedKey()}, err
}

func (c *Client) CancelOnboarding(ctx context.Context, id client.OnboardingId) {
	// if the server does not hear, it closes the host with the session
	_, _ = call(ctx, c, c.rpc.CancelOnboarding, &pb.CancelOnboardingRequest{Id: int64(id)})
}

// --- Operations ---

func (c *Client) DeployAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccount, accountId client.AccountId) error {
	_, err := operate(ctx, c, c.rpc.DeployAccount, &pb.DeployAccountRequest{Id: int64(accountId)}, side{requester: userRequester, progress: progress})
	return err
}

func (c *Client) DeployAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccounts, accountIds ...client.AccountId) error {
	_, err := operate(ctx, c, c.rpc.DeployAccounts, &pb.DeployAccountsRequest{Ids: rpc.FromIds(accountIds)}, side{requester: userRequester, accounts: progress})
	return err
}

func (c *Client) VerifyAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccount, accountId client.AccountId) error {
	_, err := operate(ctx, c, c.rpc.VerifyAccount, &pb.VerifyAccountRequest{Id: int64(accountId)}, side{requester: userRequester, progress: progress})
	return err
}

func (c *Client) VerifyAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccounts, accountIds ...client.AccountId) error {
	_, err := operate(ctx, c, c.rpc.VerifyAccounts, &pb.VerifyAccountsRequest{Ids: rpc.FromIds(accountIds)}, side{requester: userRequester, accounts: progress})
	return err
}

// CompareAccounts implements [client.Client].
func (c *Client) CompareAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccounts, accountIds ...client.AccountId) ([]client.Difference, error) {
	result, err := operate(ctx, c, c.rpc.CompareAccounts, &pb.CompareAccountsRequest{Ids: rpc.FromIds(accountIds)}, side{requester: userRequester, accounts: progress})
	return each(result.GetDifferences().GetDifferences(), err, rpc.ToDifference)
}

// InspectHost logs in with the SSH agent of this side, not the server's.
func (c *Client) InspectHost(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, connectorKey string, host string, port int, username string, credentials *client.BootstrapCredentials) (client.HostInspection, error) {
	r := &pb.InspectHostRequest{Connector: connectorKey, Host: host, Port: int64(port), Username: username}
	s := side{requester: userRequester, progress: progress}
	if credentials != nil {
		defer credentials.Zero()
		r.PrivateKey, r.Passphrase, r.Password = credentials.PrivateKey, credentials.Passphrase, credentials.Password
		if credentials.UseAgent {
			a := credentials.Agent
			if a == nil {
				a = c.options.Agent()
			}
			s.agent = func() connector.Agent { return a }
			r.UseAgent = a != nil
		}
	}
	result, err := operate(ctx, c, c.rpc.InspectHost, r, s)
	if err != nil {
		return client.HostInspection{}, err
	}
	return rpc.ToHostInspection(result.GetInspection()), nil
}

func (c *Client) ProbeOnboarding(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.OnboardingId) (client.OnboardingProbe, error) {
	result, err := operate(ctx, c, c.rpc.ProbeOnboarding, &pb.ProbeOnboardingRequest{Id: int64(id)}, side{requester: userRequester, progress: progress})
	return rpc.ToOnboardingProbe(result.GetProbe()), err
}

func (c *Client) OnboardAccount(ctx context.Context, progress chan<- client.ProgressAccount, id client.OnboardingId, description string, tags []string, selectedKeys []int) (client.Account, error) {
	result, err := operate(ctx, c, c.rpc.OnboardAccount, &pb.OnboardAccountRequest{Id: int64(id), Description: description, Tags: tags, SelectedKeys: rpc.FromIds(selectedKeys)}, side{progress: progress})
	return rpc.ToAccount(result.GetAccount()), err
}

func (c *Client) DecommissionAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DecommissionProgressAccount, id client.AccountId, force bool) error {
	_, err := operate(ctx, c, c.rpc.DecommissionAccount, &pb.DecommissionAccountRequest{Id: int64(id), Force: force}, side{requester: userRequester, progress: progress})
	return err
}

func (c *Client) RotateAccountKey(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
	_, err := operate(ctx, c, c.rpc.RotateAccountKey, &pb.RotateAccountKeyRequest{Id: int64(id), KeyType: keyType}, side{requester: userRequester, progress: progress})
	return err
}

func (c *Client) RotateAccountKeys(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccounts, keyType string, ids ...client.AccountId) error {
	_, err := operate(ctx, c, c.rpc.RotateAccountKeys, &pb.RotateAccountKeysRequest{Ids: rpc.FromIds(ids), KeyType: keyType}, side{requester: userRequester, accounts: progress})
	return err
}

func (c *Client) ProbeAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId) ([]client.HostInfo, error) {
	result, err := operate(ctx, c, c.rpc.ProbeAccount, &pb.ProbeAccountRequest{Id: int64(id)}, side{requester: userRequester, progress: progress})
	return each(result.GetHostInfos().GetInfos(), err, rpc.ToHostInfo)
}

func (c *Client) CreateAccountTransfer(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, ttl time.Duration, w io.Writer) error {
	_, err := operate(ctx, c, c.rpc.CreateAccountTransfer, &pb.CreateAccountTransferRequest{Id: int64(id), Ttl: durationpb.New(ttl)}, side{requester: userRequester, progress: progress, out: w})
	return err
}

func (c *Client) ExportData(ctx context.Context, w io.Writer, opts client.ExportOptions) error {
	_, err := operate(ctx, c, c.rpc.ExportData, &pb.ExportDataRequest{Audit: opts.Audit, AuditSince: rpc.FromTime(opts.AuditSince), AuditMax: int64(opts.AuditMax)}, side{out: w})
	return err
}

func (c *Client) ImportData(ctx context.Context, r io.Reader) error {
	_, err := operate(ctx, c, c.rpc.ImportData, &pb.ImportDataRequest{}, side{in: r})
	return err
}

func (c *Client) MaintainDatabase(ctx context.Context) error {
	_, err := operate(ctx, c, c.rpc.MaintainDatabase, &pb.MaintainDatabaseRequest{}, side{})
	return err
}

// --- Devices ---

func (c *Client) ServerFingerprint(ctx context.Context) (string, error) {
	r, err := call(ctx, c, c.rpc.ServerFingerprint, &pb.ServerFingerprintRequest{})
	return r.GetFingerprint(), err
}

func (c *Client) ListDevices(ctx context.Context) ([]client.Device, error) {
	r, err := call(ctx, c, c.rpc.ListDevices, &pb.ListDevicesRequest{})
	return each(r.GetDevices(), err, rpc.ToDevice)
}

func (c *Client) AddDevice(ctx context.Context, name string, publicKey string) (client.Device, error) {
	r, err := call(ctx, c, c.rpc.AddDevice, &pb.AddDeviceRequest{Name: name, PublicKey: publicKey})
	return one(r, err, rpc.ToDevice)
}

func (c *Client) LockDevice(ctx context.Context, id client.DeviceId) error {
	_, err := call(ctx, c, c.rpc.LockDevice, &pb.LockDeviceRequest{Id: int64(id)})
	return err
}

func (c *Client) UnlockDevice(ctx context.Context, id client.DeviceId) error {
	_, err := call(ctx, c, c.rpc.UnlockDevice, &pb.UnlockDeviceRequest{Id: int64(id)})
	return err
}

func (c *Client) RemoveDevice(ctx context.Context, id client.DeviceId) error {
	_, err := call(ctx, c, c.rpc.RemoveDevice, &pb.RemoveDeviceRequest{Id: int64(id)})
	return err
}

func (c *Client) ListDeviceAuditLogs(ctx context.Context, id client.DeviceId, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
	r, err := call(ctx, c, c.rpc.ListDeviceAuditLogs, &pb.ListDeviceAuditLogsRequest{Id: int64(id), After: int64(after), Limit: int64(limit)})
	return each(r.GetEntries(), err, rpc.ToAuditLog)
}

func (c *Client) DeviceActivity(ctx context.Context, id client.DeviceId, from time.Time) (client.DeviceActivity, error) {
	r, err := call(ctx, c, c.rpc.DeviceActivity, &pb.DeviceActivityRequest{Id: int64(id), From: rpc.FromTime(from)})
	return one(r, err, rpc.ToDeviceActivity)
}

func (c *Client) PreviewRollback(ctx context.Context, id client.DeviceId, since time.Time) (client.Rollback, error) {
	r, err := call(ctx, c, c.rpc.PreviewRollback, &pb.PreviewRollbackRequest{Id: int64(id), Since: rpc.FromTime(since)})
	return one(r, err, rpc.ToRollback)
}

func (c *Client) RollbackDevice(ctx context.Context, id client.DeviceId, since time.Time, digest string) (client.Rollback, error) {
	r, err := call(ctx, c, c.rpc.RollbackDevice, &pb.RollbackDeviceRequest{Id: int64(id), Since: rpc.FromTime(since), Digest: digest})
	return one(r, err, rpc.ToRollback)
}

func (c *Client) SetServerPassword(ctx context.Context, password string) error {
	_, err := call(ctx, c, c.rpc.SetServerPassword, &pb.SetServerPasswordRequest{Password: password})
	return err
}

// *[Client] implements [client.AdminLinker]
var _ client.AdminLinker = (*Client)(nil)

// CreateAdminLink implements [client.AdminLinker].
func (c *Client) CreateAdminLink(ctx context.Context) (client.AdminLink, error) {
	l, err := call(ctx, c, c.rpc.CreateAdminLink, &pb.CreateAdminLinkRequest{})
	return client.AdminLink{URL: l.GetUrl(), Code: l.GetCode(), Expires: rpc.ToTime(l.GetExpires())}, err
}
