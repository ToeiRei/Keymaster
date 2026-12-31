// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package rpc

import (
	"time"

	"github.com/toeirei/keymaster/v2/api"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Each converts every element of in, keeping nil.
func Each[A, B any](in []A, convert func(A) B) []B {
	if len(in) == 0 {
		return nil
	}
	out := make([]B, len(in))
	for i, a := range in {
		out[i] = convert(a)
	}
	return out
}

// FromIds and ToIds convert ids of any kind.
func FromIds[T ~int](ids []T) []int64 { return Each(ids, func(id T) int64 { return int64(id) }) }

// ToIds is the way back of [FromIds].
func ToIds[T ~int](ids []int64) []T { return Each(ids, func(id int64) T { return T(id) }) }

// FromTime converts a time; the zero one is unset.
func FromTime(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

// ToTime is the way back of [FromTime].
func ToTime(t *timestamppb.Timestamp) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.AsTime()
}

// FromPublicKey converts a key.
func FromPublicKey(k api.PublicKey) *pb.PublicKey {
	return &pb.PublicKey{
		Id: int64(k.Id), Algorithm: valid(k.Algorithm), Data: valid(k.Data), Comment: valid(k.Comment), Description: valid(k.Description),
		ExpiresAt: FromTime(k.ExpiresAt), Tags: k.Tags,
	}
}

// ToPublicKey is the way back of [FromPublicKey].
func ToPublicKey(k *pb.PublicKey) api.PublicKey {
	return api.PublicKey{api.PublicKeyId(k.GetId()), k.GetAlgorithm(), k.GetData(), k.GetComment(), k.GetDescription(), ToTime(k.GetExpiresAt()), k.GetTags()}
}

// FromSecretField converts a field; the value of a stored credential was left
// out by the core.
func FromSecretField(f api.SecretField) *pb.SecretField {
	return &pb.SecretField{
		Key: f.Key, Label: FromText(f.Label), Value: valid(f.Value), Multiline: f.Multiline, Masked: f.Masked, Sensitive: f.Sensitive, IsSet: f.IsSet, Public: valid(f.Public),
		Choices: Each(f.Choices, func(c api.SecretChoice) *pb.SecretChoice {
			return &pb.SecretChoice{Value: c.Value, Label: FromText(c.Label)}
		}),
	}
}

// ToSecretField is the way back of [FromSecretField].
func ToSecretField(f *pb.SecretField) api.SecretField {
	return api.SecretField{f.GetKey(), ToText(f.GetLabel()), f.GetValue(), f.GetMultiline(), f.GetMasked(), f.GetSensitive(), f.GetIsSet(), f.GetPublic(),
		Each(f.GetChoices(), func(c *pb.SecretChoice) api.SecretChoice { return api.SecretChoice{c.GetValue(), ToText(c.GetLabel())} })}
}

// FromAccount converts an account.
func FromAccount(a api.Account) *pb.Account {
	return &pb.Account{
		Id: int64(a.Id), Username: valid(a.Username), Host: valid(a.Host), Port: int64(a.Port), Description: valid(a.Description), Serial: int64(a.Serial),
		Connector: a.Connector, ConnectorSecret: Each(a.ConnectorSecret, FromSecretField), IsActive: a.IsActive, Tags: a.Tags, UnusualServer: valid(a.UnusualServer),
	}
}

// ToAccount is the way back of [FromAccount].
func ToAccount(a *pb.Account) api.Account {
	return api.Account{api.AccountId(a.GetId()), a.GetUsername(), a.GetHost(), int(a.GetPort()), a.GetDescription(), int(a.GetSerial()),
		a.GetConnector(), Each(a.GetConnectorSecret(), ToSecretField), a.GetIsActive(), a.GetTags(), a.GetUnusualServer()}
}

// FromAccountData converts what is to be stored about an account.
func FromAccountData(d api.AccountData) *pb.AccountData {
	return &pb.AccountData{
		Username: valid(d.Username), Host: valid(d.Host), Port: int64(d.Port), Description: valid(d.Description), Connector: d.Connector,
		Secret: d.Secret, Tags: Each(d.Tags, valid), ClearSecret: d.ClearSecret,
	}
}

// ToAccountData is the way back of [FromAccountData].
func ToAccountData(d *pb.AccountData) api.AccountData {
	return api.AccountData{d.GetUsername(), d.GetHost(), int(d.GetPort()), d.GetDescription(), d.GetConnector(), d.GetSecret(), d.GetTags(), d.GetClearSecret()}
}

// FromAccess converts how a key reaches an account.
func FromAccess(a api.Access) *pb.Access {
	return &pb.Access{
		PublicKey: FromPublicKey(a.PublicKey), ExpiresAt: FromTime(a.ExpiresAt), AllAccounts: a.AllAccounts,
		Via: Each(a.Via, fromAccessSource),
	}
}

// ToAccess is the way back of [FromAccess].
func ToAccess(a *pb.Access) api.Access {
	return api.Access{ToPublicKey(a.GetPublicKey()), ToTime(a.GetExpiresAt()), a.GetAllAccounts(),
		Each(a.GetVia(), toAccessSource)}
}

// FromDifference converts what sets a host apart.
func FromDifference(d api.Difference) *pb.Difference {
	return &pb.Difference{
		Account: int64(d.Account), InSync: d.InSync, Detailed: d.Detailed, Keys: Each(d.Keys, fromKeyDifference),
		Lines: Each(d.Lines, func(l api.LineDifference) *pb.LineDifference {
			return &pb.LineDifference{Change: pb.Change(l.Change), Text: valid(l.Text)}
		}),
	}
}

// ToDifference is the way back of [FromDifference].
func ToDifference(d *pb.Difference) api.Difference {
	return api.Difference{api.AccountId(d.GetAccount()), d.GetInSync(), d.GetDetailed(), Each(d.GetKeys(), toKeyDifference),
		Each(d.GetLines(), func(l *pb.LineDifference) api.LineDifference {
			return api.LineDifference{api.Change(l.GetChange()), l.GetText()}
		})}
}

func fromKeyDifference(k api.KeyDifference) *pb.KeyDifference {
	return &pb.KeyDifference{
		Change: pb.Change(k.Change), Reason: pb.ChangeReason(k.Reason), PublicKey: int64(k.PublicKey), Algorithm: valid(k.Algorithm), Data: valid(k.Data),
		Comment: valid(k.Comment), HostComment: valid(k.HostComment), HostOptions: valid(k.HostOptions), System: k.System,
		HostExpiresAt: FromTime(k.HostExpiresAt), ExpiresAt: FromTime(k.ExpiresAt), Via: Each(k.Via, fromAccessSource),
	}
}

func toKeyDifference(k *pb.KeyDifference) api.KeyDifference {
	return api.KeyDifference{api.Change(k.GetChange()), api.ChangeReason(k.GetReason()), api.PublicKeyId(k.GetPublicKey()), k.GetAlgorithm(), k.GetData(),
		k.GetComment(), k.GetHostComment(), k.GetHostOptions(), k.GetSystem(), ToTime(k.GetHostExpiresAt()), ToTime(k.GetExpiresAt()), Each(k.GetVia(), toAccessSource)}
}

func fromAccessSource(s api.AccessSource) *pb.AccessSource {
	return &pb.AccessSource{Rule: int64(s.Rule), ExpiresAt: FromTime(s.ExpiresAt)}
}

func toAccessSource(s *pb.AccessSource) api.AccessSource {
	return api.AccessSource{api.RuleId(s.GetRule()), ToTime(s.GetExpiresAt())}
}

// FromHostInfo converts a line about a host.
func FromHostInfo(i api.HostInfo) *pb.HostInfo {
	return &pb.HostInfo{Label: FromText(i.Label), Value: FromText(i.Value)}
}

// ToHostInfo is the way back of [FromHostInfo].
func ToHostInfo(i *pb.HostInfo) api.HostInfo {
	return api.HostInfo{ToText(i.GetLabel()), ToText(i.GetValue())}
}

// FromServer converts a server release.
func FromServer(s api.Server) *pb.Server {
	return &pb.Server{Name: valid(s.Name), Version: valid(s.Version), Unusual: s.Unusual, Accounts: FromIds(s.Accounts)}
}

// ToServer is the way back of [FromServer].
func ToServer(s *pb.Server) api.Server {
	return api.Server{s.GetName(), s.GetVersion(), s.GetUnusual(), ToIds[api.AccountId](s.GetAccounts())}
}

// FromAccountHealth converts what is known of an account's host.
func FromAccountHealth(h api.AccountHealth) *pb.AccountHealth {
	return &pb.AccountHealth{
		Account: int64(h.Account), Server: valid(h.Server), Version: valid(h.Version), Unusual: h.Unusual, SystemKeyType: h.SystemKeyType,
		LastContact: FromTime(h.LastContact), Failures: int64(h.Failures), LastFailure: FromTime(h.LastFailure), FailureCategory: h.FailureCategory,
		Findings: Each(h.Findings, func(f api.Finding) *pb.Finding { return &pb.Finding{Code: f.Code, Detail: valid(f.Detail)} }),
	}
}

// ToAccountHealth is the way back of [FromAccountHealth].
func ToAccountHealth(h *pb.AccountHealth) api.AccountHealth {
	return api.AccountHealth{api.AccountId(h.GetAccount()), h.GetServer(), h.GetVersion(), h.GetUnusual(), h.GetSystemKeyType(),
		ToTime(h.GetLastContact()), int(h.GetFailures()), ToTime(h.GetLastFailure()), h.GetFailureCategory(),
		Each(h.GetFindings(), func(f *pb.Finding) api.Finding { return api.Finding{f.GetCode(), f.GetDetail()} })}
}

// FromTag converts a tag.
func FromTag(t api.Tag) *pb.Tag {
	return &pb.Tag{Name: valid(t.Name), Color: valid(t.Color), Description: valid(t.Description), PublicKeys: int64(t.PublicKeys), Accounts: int64(t.Accounts), Rules: int64(t.Rules)}
}

// ToTag is the way back of [FromTag].
func ToTag(t *pb.Tag) api.Tag {
	return api.Tag{t.GetName(), t.GetColor(), t.GetDescription(), int(t.GetPublicKeys()), int(t.GetAccounts()), int(t.GetRules())}
}

// FromRule converts a rule.
func FromRule(r api.Rule) *pb.Rule {
	return &pb.Rule{
		Id: int64(r.Id), PublicKeyId: int64(r.PublicKeyId), PublicKeyTag: valid(r.PublicKeyTag),
		AccountId: int64(r.AccountId), AccountTag: valid(r.AccountTag), ExpiresAt: FromTime(r.ExpiresAt),
	}
}

// ToRule is the way back of [FromRule].
func ToRule(r *pb.Rule) api.Rule {
	return api.Rule{api.RuleId(r.GetId()), api.PublicKeyId(r.GetPublicKeyId()), r.GetPublicKeyTag(), api.AccountId(r.GetAccountId()), r.GetAccountTag(), ToTime(r.GetExpiresAt())}
}

// FromAuditLog converts an audit log entry.
func FromAuditLog(l api.AuditLog) *pb.AuditLog {
	return &pb.AuditLog{
		Id: int64(l.Id), Timestamp: FromTime(l.Timestamp), Action: l.Action,
		Details: Each(l.Details, func(d api.AuditLogDetail) *pb.AuditLogDetail {
			return &pb.AuditLogDetail{Key: valid(d.Key), Value: valid(d.Value)}
		}),
		Hostname: valid(l.Metadata.Hostname), Hostuser: valid(l.Metadata.Hostuser), Referer: valid(l.Metadata.Referer),
		Changes: Each(l.Changes, fromAuditChange),
	}
}

// ToAuditLog is the way back of [FromAuditLog].
func ToAuditLog(l *pb.AuditLog) api.AuditLog {
	return api.AuditLog{api.AuditLogId(l.GetId()), ToTime(l.GetTimestamp()), l.GetAction(),
		Each(l.GetDetails(), func(d *pb.AuditLogDetail) api.AuditLogDetail { return api.AuditLogDetail{d.GetKey(), d.GetValue()} }),
		api.AuditLogMetadata{l.GetHostname(), l.GetHostuser(), l.GetReferer()}, Each(l.GetChanges(), toAuditChange)}
}

func fromAuditChange(c api.AuditChange) *pb.AuditChange {
	return &pb.AuditChange{
		Kind: pb.RecordKind(c.Record.Kind), Id: int64(c.Record.Id), Name: valid(c.Record.Name),
		Field: c.Field, Before: valid(c.Before), After: valid(c.After), Secret: c.Secret,
	}
}

func toAuditChange(c *pb.AuditChange) api.AuditChange {
	return api.AuditChange{api.Record{api.RecordKind(c.GetKind()), int(c.GetId()), c.GetName()}, c.GetField(), c.GetBefore(), c.GetAfter(), c.GetSecret()}
}

// FromDevice converts a paired device.
func FromDevice(d api.Device) *pb.Device {
	return &pb.Device{
		Id: int64(d.Id), Name: valid(d.Name), PublicKey: d.PublicKey, Fingerprint: d.Fingerprint, Added: FromTime(d.Added),
		LastSeen: FromTime(d.LastSeen), LastAddress: d.LastAddress, Locked: d.Locked, Removed: d.Removed,
	}
}

// ToDevice is the way back of [FromDevice].
func ToDevice(d *pb.Device) api.Device {
	return api.Device{api.DeviceId(d.GetId()), d.GetName(), d.GetPublicKey(), d.GetFingerprint(), ToTime(d.GetAdded()),
		ToTime(d.GetLastSeen()), d.GetLastAddress(), d.GetLocked(), d.GetRemoved()}
}

// FromRollback converts what a rollback does.
func FromRollback(r api.Rollback) *pb.Rollback {
	return &pb.Rollback{
		Undone: Each(r.Undone, fromAuditChange), Kept: Each(r.Kept, fromAuditChange),
		OnHosts: Each(r.OnHosts, FromAuditLog), Accounts: FromIds(r.Accounts), Digest: r.Digest,
	}
}

// ToRollback is the way back of [FromRollback].
func ToRollback(r *pb.Rollback) api.Rollback {
	return api.Rollback{Each(r.GetUndone(), toAuditChange), Each(r.GetKept(), toAuditChange),
		Each(r.GetOnHosts(), ToAuditLog), ToIds[api.AccountId](r.GetAccounts()), r.GetDigest()}
}

// FromDeviceActivity converts when a device did something.
func FromDeviceActivity(a api.DeviceActivity) *pb.DeviceActivityResponse {
	return &pb.DeviceActivityResponse{KeptSince: FromTime(a.KeptSince), Counts: Each(a.Counts, func(c api.ActivityCount) *pb.ActivityCount {
		return &pb.ActivityCount{Start: FromTime(c.Start), Count: int64(c.Count)}
	})}
}

// ToDeviceActivity is the way back of [FromDeviceActivity].
func ToDeviceActivity(a *pb.DeviceActivityResponse) api.DeviceActivity {
	return api.DeviceActivity{Each(a.GetCounts(), func(c *pb.ActivityCount) api.ActivityCount {
		return api.ActivityCount{ToTime(c.GetStart()), int(c.GetCount())}
	}), ToTime(a.GetKeptSince())}
}

// FromHostInspection converts what was found on a new host.
func FromHostInspection(in api.HostInspection) *pb.HostInspection {
	return &pb.HostInspection{
		Id: int64(in.Id), Keys: Each(in.Keys, FromPublicKey), Skipped: Each(in.Skipped, valid), CanProbe: in.CanProbe,
		Doubtful: FromIds(in.Doubtful), NewKey: Each(in.NewKey, FromHostInfo),
	}
}

// ToHostInspection is the way back of [FromHostInspection].
func ToHostInspection(in *pb.HostInspection) api.HostInspection {
	return api.HostInspection{api.OnboardingId(in.GetId()), Each(in.GetKeys(), ToPublicKey), in.GetSkipped(), in.GetCanProbe(), ToIds[int](in.GetDoubtful()), Each(in.GetNewKey(), ToHostInfo)}
}

// FromOnboardingProbe converts the result of testing a new host.
func FromOnboardingProbe(p api.OnboardingProbe) *pb.OnboardingProbe {
	return &pb.OnboardingProbe{Found: Each(p.Found, FromHostInfo), NewKey: Each(p.NewKey, FromHostInfo)}
}

// ToOnboardingProbe is the way back of [FromOnboardingProbe].
func ToOnboardingProbe(p *pb.OnboardingProbe) api.OnboardingProbe {
	return api.OnboardingProbe{Each(p.GetFound(), ToHostInfo), Each(p.GetNewKey(), ToHostInfo)}
}

// FromProgress converts the progress on one account.
func FromProgress(p api.ProgressAccount) *pb.Progress {
	return &pb.Progress{Progress: p.Progress, Status: FromText(p.Status)}
}

// ToProgress is the way back of [FromProgress].
func ToProgress(p *pb.Progress) api.ProgressAccount {
	return api.ProgressAccount{Progress: p.GetProgress(), Status: ToText(p.GetStatus())}
}

// FromAccountsProgress converts the progress on several accounts.
func FromAccountsProgress(p api.ProgressAccounts) *pb.AccountsProgress {
	out := &pb.AccountsProgress{Accounts: make(map[int64]*pb.AccountsProgress_Account, len(p.Accounts))}
	for id, a := range p.Accounts {
		one := &pb.AccountsProgress_Account{}
		if a != nil {
			one.Progress, one.Error = FromProgress(a.ProgressAccount), FromError(a.Err)
		}
		out.Accounts[int64(id)] = one
	}
	return out
}

// ToAccountsProgress is the way back of [FromAccountsProgress].
func ToAccountsProgress(p *pb.AccountsProgress) api.ProgressAccounts {
	out := api.ProgressAccounts{Accounts: make(map[api.AccountId]*api.ProgressAccountWithError, len(p.GetAccounts()))}
	for id, a := range p.GetAccounts() {
		if a.GetProgress() == nil {
			out.Accounts[api.AccountId(id)] = nil
			continue
		}
		out.Accounts[api.AccountId(id)] = &api.ProgressAccountWithError{ToProgress(a.GetProgress()), ToError(a.GetError())}
	}
	return out
}

// FromRecord converts the name of a record.
func FromRecord(r api.Record) *pb.LeaseRecordRequest {
	return &pb.LeaseRecordRequest{Kind: pb.RecordKind(r.Kind), Id: int64(r.Id), Name: valid(r.Name)}
}

// ToRecord is the way back of [FromRecord].
func ToRecord(r *pb.LeaseRecordRequest) api.Record {
	return api.Record{api.RecordKind(r.GetKind()), int(r.GetId()), r.GetName()}
}
