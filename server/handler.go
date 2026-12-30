// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package server

import (
	"context"
	"io"

	"connectrpc.com/connect"
	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1/keymasterv1connect"
	"github.com/toeirei/keymaster/v2/i18n"
	"google.golang.org/protobuf/types/known/durationpb"
)

// handler turns calls into those of the service.
type handler struct{ s *Server }

// *[handler] implements [keymasterv1connect.KeymasterServiceHandler]
var _ keymasterv1connect.KeymasterServiceHandler = (*handler)(nil)

func empty(err error) (*pb.Empty, error) {
	if err != nil {
		return nil, err
	}
	return &pb.Empty{}, nil
}

// one converts the result of a call that returns a record.
func one[A, B any](a A, err error, convert func(A) *B) (*B, error) {
	if err != nil {
		return nil, err
	}
	return convert(a), nil
}

func fromKeys(ks []api.PublicKey) *pb.PublicKeys {
	return &pb.PublicKeys{Keys: rpc.Each(ks, rpc.FromPublicKey)}
}

func fromAccounts(as []api.Account) *pb.Accounts {
	return &pb.Accounts{Accounts: rpc.Each(as, rpc.FromAccount)}
}

func fromHostInfos(is []api.HostInfo) *pb.HostInfos {
	return &pb.HostInfos{Infos: rpc.Each(is, rpc.FromHostInfo)}
}

// --- Sessions ---

func (h *handler) OpenSession(ctx context.Context, r *pb.OpenSessionRequest) (*pb.OpenSessionResponse, error) {
	sess, err := h.s.open(ctx, r.GetReferer(), nil)
	if err != nil {
		return nil, err
	}
	return &pb.OpenSessionResponse{Session: sess.id, Timeout: durationpb.New(api.LeaseTTL)}, nil
}

func (h *handler) KeepAlive(context.Context, *pb.KeepAliveRequest) (*pb.Empty, error) {
	return &pb.Empty{}, nil
}

func (h *handler) CloseSession(ctx context.Context, _ *pb.CloseSessionRequest) (*pb.Empty, error) {
	sessionOf(ctx).end()
	return &pb.Empty{}, nil
}

// --- Running operations ---

func (h *handler) Answer(ctx context.Context, r *pb.AnswerRequest) (*pb.Empty, error) {
	// an operation that has ended needs no answer anymore
	if o := sessionOf(ctx).operation(r.GetOperation()); o != nil {
		o.answer(r)
	}
	return &pb.Empty{}, nil
}

func (h *handler) Cancel(ctx context.Context, r *pb.CancelRequest) (*pb.Empty, error) {
	if o := sessionOf(ctx).operation(r.GetOperation()); o != nil {
		o.cancel()
	}
	return &pb.Empty{}, nil
}

// --- Public keys ---

func (h *handler) CreatePublicKey(ctx context.Context, r *pb.CreatePublicKeyRequest) (*pb.PublicKey, error) {
	k, err := h.s.service.CreatePublicKey(ctx, r.GetKey(), r.GetComment(), r.GetDescription(), rpc.ToTime(r.GetExpiresAt()))
	return one(k, err, rpc.FromPublicKey)
}

func (h *handler) GetPublicKey(ctx context.Context, r *pb.GetPublicKeyRequest) (*pb.PublicKey, error) {
	k, err := h.s.service.GetPublicKey(ctx, api.PublicKeyId(r.GetId()))
	return one(k, err, rpc.FromPublicKey)
}

func (h *handler) GetPublicKeys(ctx context.Context, r *pb.GetPublicKeysRequest) (*pb.PublicKeys, error) {
	ks, err := h.s.service.GetPublicKeys(ctx, rpc.ToIds[api.PublicKeyId](r.GetIds())...)
	return one(ks, err, fromKeys)
}

func (h *handler) ListPublicKeys(ctx context.Context, _ *pb.ListPublicKeysRequest) (*pb.PublicKeys, error) {
	ks, err := h.s.service.ListPublicKeys(ctx)
	return one(ks, err, fromKeys)
}

func (h *handler) ListAccountKeys(ctx context.Context, r *pb.ListAccountKeysRequest) (*pb.PublicKeys, error) {
	ks, err := h.s.service.ListAccountKeys(ctx, api.AccountId(r.GetAccountId()), r.GetExpired())
	return one(ks, err, fromKeys)
}

func (h *handler) UpdatePublicKey(ctx context.Context, r *pb.UpdatePublicKeyRequest) (*pb.PublicKey, error) {
	k, err := h.s.service.UpdatePublicKey(ctx, api.PublicKeyId(r.GetId()), r.GetComment(), r.GetDescription(), rpc.ToTime(r.GetExpiresAt()))
	return one(k, err, rpc.FromPublicKey)
}

func (h *handler) DeletePublicKeys(ctx context.Context, r *pb.DeletePublicKeysRequest) (*pb.Empty, error) {
	return empty(h.s.service.DeletePublicKeys(ctx, rpc.ToIds[api.PublicKeyId](r.GetIds())...))
}

func (h *handler) SetPublicKeyTags(ctx context.Context, r *pb.SetPublicKeyTagsRequest) (*pb.Empty, error) {
	return empty(h.s.service.SetPublicKeyTags(ctx, api.PublicKeyId(r.GetId()), r.GetTags()))
}

func (h *handler) AddPublicKey(ctx context.Context, r *pb.AddPublicKeyRequest) (*pb.PublicKey, error) {
	k, err := h.s.service.AddPublicKey(ctx, api.NewPublicKey{r.GetAlgorithm(), r.GetData(), r.GetComment(), r.GetDescription(), rpc.ToTime(r.GetExpiresAt()), r.GetTags(), r.GetAllAccounts()})
	return one(k, err, rpc.FromPublicKey)
}

func (h *handler) EditPublicKey(ctx context.Context, r *pb.EditPublicKeyRequest) (*pb.PublicKey, error) {
	k, err := h.s.service.EditPublicKey(ctx, api.PublicKeyId(r.GetId()), r.GetComment(), r.GetDescription(), rpc.ToTime(r.GetExpiresAt()), r.GetTags())
	return one(k, err, rpc.FromPublicKey)
}

func (h *handler) ChangeKeyTags(ctx context.Context, r *pb.ChangeKeyTagsRequest) (*pb.Empty, error) {
	return empty(h.s.service.ChangeKeyTags(ctx, rpc.ToIds[api.PublicKeyId](r.GetIds()), r.GetAdd(), r.GetRemove()))
}

// --- Accounts ---

func (h *handler) CreateAccount(ctx context.Context, r *pb.CreateAccountRequest) (*pb.Account, error) {
	a, err := h.s.service.CreateAccount(ctx, r.GetUsername(), r.GetHost(), int(r.GetPort()), r.GetDescription(), r.GetConnector(), r.GetSecret())
	return one(a, err, rpc.FromAccount)
}

func (h *handler) GetAccount(ctx context.Context, r *pb.GetAccountRequest) (*pb.Account, error) {
	a, err := h.s.service.GetAccount(ctx, api.AccountId(r.GetId()))
	return one(a, err, rpc.FromAccount)
}

func (h *handler) GetAccounts(ctx context.Context, r *pb.GetAccountsRequest) (*pb.Accounts, error) {
	as, err := h.s.service.GetAccounts(ctx, rpc.ToIds[api.AccountId](r.GetIds())...)
	return one(as, err, fromAccounts)
}

func (h *handler) ListAccounts(ctx context.Context, _ *pb.ListAccountsRequest) (*pb.Accounts, error) {
	as, err := h.s.service.ListAccounts(ctx)
	return one(as, err, fromAccounts)
}

func (h *handler) ListAccountsDirty(ctx context.Context, _ *pb.ListAccountsDirtyRequest) (*pb.Accounts, error) {
	as, err := h.s.service.ListAccountsDirty(ctx)
	return one(as, err, fromAccounts)
}

func (h *handler) ListKeyAccounts(ctx context.Context, r *pb.ListKeyAccountsRequest) (*pb.Accounts, error) {
	as, err := h.s.service.ListKeyAccounts(ctx, api.PublicKeyId(r.GetPublicKeyId()), r.GetExpired())
	return one(as, err, fromAccounts)
}

func (h *handler) ListAccountAccess(ctx context.Context, r *pb.ListAccountAccessRequest) (*pb.ListAccountAccessResponse, error) {
	as, err := h.s.service.ListAccountAccess(ctx, api.AccountId(r.GetAccountId()))
	return one(as, err, func(as []api.Access) *pb.ListAccountAccessResponse {
		return &pb.ListAccountAccessResponse{Access: rpc.Each(as, rpc.FromAccess)}
	})
}

func (h *handler) AccountHostInfo(ctx context.Context, r *pb.AccountHostInfoRequest) (*pb.HostInfos, error) {
	is, err := h.s.service.AccountHostInfo(ctx, api.AccountId(r.GetId()))
	return one(is, err, fromHostInfos)
}

func (h *handler) ListServers(ctx context.Context, _ *pb.ListServersRequest) (*pb.ListServersResponse, error) {
	ss, err := h.s.service.ListServers(ctx)
	return one(ss, err, func(ss []api.Server) *pb.ListServersResponse {
		return &pb.ListServersResponse{Servers: rpc.Each(ss, rpc.FromServer)}
	})
}

func (h *handler) ListAccountHealth(ctx context.Context, _ *pb.ListAccountHealthRequest) (*pb.ListAccountHealthResponse, error) {
	hs, err := h.s.service.ListAccountHealth(ctx)
	return one(hs, err, func(hs []api.AccountHealth) *pb.ListAccountHealthResponse {
		return &pb.ListAccountHealthResponse{Health: rpc.Each(hs, rpc.FromAccountHealth)}
	})
}

func (h *handler) SetAccountTags(ctx context.Context, r *pb.SetAccountTagsRequest) (*pb.Empty, error) {
	return empty(h.s.service.SetAccountTags(ctx, api.AccountId(r.GetId()), r.GetTags()))
}

func (h *handler) ChangeAccountTags(ctx context.Context, r *pb.ChangeAccountTagsRequest) (*pb.Empty, error) {
	return empty(h.s.service.ChangeAccountTags(ctx, rpc.ToIds[api.AccountId](r.GetIds()), r.GetAdd(), r.GetRemove()))
}

func (h *handler) AddAccount(ctx context.Context, r *pb.AddAccountRequest) (*pb.Account, error) {
	a, err := h.s.service.AddAccount(ctx, rpc.ToAccountData(r.GetData()))
	return one(a, err, rpc.FromAccount)
}

func (h *handler) EditAccount(ctx context.Context, r *pb.EditAccountRequest) (*pb.Account, error) {
	a, err := h.s.service.EditAccount(ctx, api.AccountId(r.GetId()), rpc.ToAccountData(r.GetData()))
	return one(a, err, rpc.FromAccount)
}

func (h *handler) UpdateAccount(ctx context.Context, r *pb.UpdateAccountRequest) (*pb.Account, error) {
	a, err := h.s.service.UpdateAccount(ctx, api.AccountId(r.GetId()), r.GetUsername(), r.GetHost(), int(r.GetPort()), r.GetDescription(), r.GetConnector(), r.GetSecret())
	return one(a, err, rpc.FromAccount)
}

func (h *handler) SetAccountActive(ctx context.Context, r *pb.SetAccountActiveRequest) (*pb.Account, error) {
	a, err := h.s.service.SetAccountActive(ctx, api.AccountId(r.GetId()), r.GetActive())
	return one(a, err, rpc.FromAccount)
}

func (h *handler) SetAccountsActive(ctx context.Context, r *pb.SetAccountsActiveRequest) (*pb.Empty, error) {
	return empty(h.s.service.SetAccountsActive(ctx, r.GetActive(), rpc.ToIds[api.AccountId](r.GetIds())...))
}

func (h *handler) DeleteAccounts(ctx context.Context, r *pb.DeleteAccountsRequest) (*pb.Empty, error) {
	return empty(h.s.service.DeleteAccounts(ctx, rpc.ToIds[api.AccountId](r.GetIds())...))
}

func (h *handler) IsAccountDirty(ctx context.Context, r *pb.IsAccountDirtyRequest) (*pb.IsAccountDirtyResponse, error) {
	dirty, err := h.s.service.IsAccountDirty(ctx, api.AccountId(r.GetId()))
	return one(dirty, err, func(dirty bool) *pb.IsAccountDirtyResponse { return &pb.IsAccountDirtyResponse{Dirty: dirty} })
}

// --- Tags and rules ---

func (h *handler) ListTags(ctx context.Context, _ *pb.ListTagsRequest) (*pb.ListTagsResponse, error) {
	ts, err := h.s.service.ListTags(ctx)
	return one(ts, err, func(ts []api.Tag) *pb.ListTagsResponse {
		return &pb.ListTagsResponse{Tags: rpc.Each(ts, rpc.FromTag)}
	})
}

func (h *handler) UpdateTag(ctx context.Context, r *pb.UpdateTagRequest) (*pb.Empty, error) {
	return empty(h.s.service.UpdateTag(ctx, r.GetName(), r.GetColor(), r.GetDescription()))
}

func (h *handler) RenameTag(ctx context.Context, r *pb.RenameTagRequest) (*pb.Empty, error) {
	return empty(h.s.service.RenameTag(ctx, r.GetOldName(), r.GetNewName()))
}

func (h *handler) EditTag(ctx context.Context, r *pb.EditTagRequest) (*pb.Empty, error) {
	return empty(h.s.service.EditTag(ctx, r.GetName(), rpc.ToTag(r.GetTag())))
}

func (h *handler) MergeTags(ctx context.Context, r *pb.MergeTagsRequest) (*pb.Empty, error) {
	return empty(h.s.service.MergeTags(ctx, r.GetOthers(), r.GetKeep()))
}

func (h *handler) DeleteTags(ctx context.Context, r *pb.DeleteTagsRequest) (*pb.Empty, error) {
	return empty(h.s.service.DeleteTags(ctx, r.GetNames()...))
}

func (h *handler) CreateRule(ctx context.Context, r *pb.CreateRuleRequest) (*pb.Rule, error) {
	rule, err := h.s.service.CreateRule(ctx, rpc.ToRule(r.GetRule()))
	return one(rule, err, rpc.FromRule)
}

func (h *handler) ListRules(ctx context.Context, r *pb.ListRulesRequest) (*pb.ListRulesResponse, error) {
	rs, err := h.s.service.ListRules(ctx, r.GetExpired())
	return one(rs, err, func(rs []api.Rule) *pb.ListRulesResponse {
		return &pb.ListRulesResponse{Rules: rpc.Each(rs, rpc.FromRule)}
	})
}

func (h *handler) UpdateRule(ctx context.Context, r *pb.UpdateRuleRequest) (*pb.Rule, error) {
	rule, err := h.s.service.UpdateRule(ctx, api.RuleId(r.GetId()), rpc.ToTime(r.GetExpiresAt()))
	return one(rule, err, rpc.FromRule)
}

func (h *handler) DeleteRule(ctx context.Context, r *pb.DeleteRuleRequest) (*pb.Empty, error) {
	return empty(h.s.service.DeleteRule(ctx, api.RuleId(r.GetId())))
}

func (h *handler) DeleteRules(ctx context.Context, r *pb.DeleteRulesRequest) (*pb.Empty, error) {
	return empty(h.s.service.DeleteRules(ctx, rpc.ToIds[api.RuleId](r.GetIds())...))
}

func (h *handler) ChangeRules(ctx context.Context, r *pb.ChangeRulesRequest) (*pb.Empty, error) {
	return empty(h.s.service.ChangeRules(ctx, rpc.Each(r.GetCreate(), rpc.ToRule), rpc.ToIds[api.RuleId](r.GetRemove())))
}

// --- Leases ---

func (h *handler) LeaseRecord(ctx context.Context, r *pb.LeaseRecordRequest) (*pb.LeaseRecordResponse, error) {
	id, err := h.s.service.LeaseRecord(ctx, rpc.ToRecord(r))
	return one(id, err, func(id api.LeaseId) *pb.LeaseRecordResponse { return &pb.LeaseRecordResponse{Id: int64(id)} })
}

func (h *handler) RenewLease(ctx context.Context, r *pb.RenewLeaseRequest) (*pb.Empty, error) {
	return empty(h.s.service.RenewLease(ctx, api.LeaseId(r.GetId())))
}

func (h *handler) ReleaseLease(ctx context.Context, r *pb.ReleaseLeaseRequest) (*pb.Empty, error) {
	h.s.service.ReleaseLease(ctx, api.LeaseId(r.GetId()))
	return &pb.Empty{}, nil
}

// --- Other ---

func (h *handler) ListAuditLogs(ctx context.Context, r *pb.ListAuditLogsRequest) (*pb.ListAuditLogsResponse, error) {
	ls, err := h.s.service.ListAuditLogs(ctx, api.AuditLogId(r.GetAfter()), int(r.GetLimit()))
	return one(ls, err, func(ls []api.AuditLog) *pb.ListAuditLogsResponse {
		return &pb.ListAuditLogsResponse{Entries: rpc.Each(ls, rpc.FromAuditLog)}
	})
}

func (h *handler) ListConnectorKeys(ctx context.Context, _ *pb.ListConnectorKeysRequest) (*pb.ListConnectorKeysResponse, error) {
	ks, err := h.s.service.ListConnectorKeys(ctx)
	return one(ks, err, func(ks []string) *pb.ListConnectorKeysResponse { return &pb.ListConnectorKeysResponse{Keys: ks} })
}

func (h *handler) ConnectorSecretFields(ctx context.Context, r *pb.ConnectorSecretFieldsRequest) (*pb.ConnectorSecretFieldsResponse, error) {
	fs, err := h.s.service.ConnectorSecretFields(ctx, r.GetConnector())
	return one(fs, err, func(fs []api.SecretField) *pb.ConnectorSecretFieldsResponse {
		return &pb.ConnectorSecretFieldsResponse{Fields: rpc.Each(fs, rpc.FromSecretField)}
	})
}

func (h *handler) NewBootstrapKey(ctx context.Context, r *pb.NewBootstrapKeyRequest) (*pb.NewBootstrapKeyResponse, error) {
	k, err := h.s.service.NewBootstrapKey(ctx, r.GetConnector())
	return one(k, err, func(k api.BootstrapKey) *pb.NewBootstrapKeyResponse {
		return &pb.NewBootstrapKeyResponse{PrivateKey: k.PrivateKey, AuthorizedKey: k.AuthorizedKey}
	})
}

func (h *handler) CancelOnboarding(ctx context.Context, r *pb.CancelOnboardingRequest) (*pb.Empty, error) {
	id, sess := api.OnboardingId(r.GetId()), sessionOf(ctx)
	if sess.hasOnboarding(id) {
		h.s.service.CancelOnboarding(ctx, id)
		sess.dropOnboarding(id)
	}
	return &pb.Empty{}, nil
}

// --- Operations ---

func (h *handler) DeployAccount(ctx context.Context, r *pb.DeployAccountRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.progress(func(p chan<- api.ProgressAccount) error {
			return h.s.service.DeployAccount(ctx, o, p, api.AccountId(r.GetId()))
		})
	})
}

func (h *handler) DeployAccounts(ctx context.Context, r *pb.DeployAccountsRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.accountsProgress(func(p chan<- api.ProgressAccounts) error {
			return h.s.service.DeployAccounts(ctx, o, p, rpc.ToIds[api.AccountId](r.GetIds())...)
		})
	})
}

func (h *handler) VerifyAccount(ctx context.Context, r *pb.VerifyAccountRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.progress(func(p chan<- api.ProgressAccount) error {
			return h.s.service.VerifyAccount(ctx, o, p, api.AccountId(r.GetId()))
		})
	})
}

func (h *handler) VerifyAccounts(ctx context.Context, r *pb.VerifyAccountsRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.accountsProgress(func(p chan<- api.ProgressAccounts) error {
			return h.s.service.VerifyAccounts(ctx, o, p, rpc.ToIds[api.AccountId](r.GetIds())...)
		})
	})
}

func (h *handler) CompareAccounts(ctx context.Context, r *pb.CompareAccountsRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		var differences []api.Difference
		err := o.accountsProgress(func(p chan<- api.ProgressAccounts) (err error) {
			differences, err = h.s.service.CompareAccounts(ctx, o, p, rpc.ToIds[api.AccountId](r.GetIds())...)
			return err
		})
		return &pb.Result{Value: &pb.Result_Differences{Differences: &pb.Differences{Differences: rpc.Each(differences, rpc.FromDifference)}}}, err
	})
}

func (h *handler) InspectHost(ctx context.Context, r *pb.InspectHostRequest, stream *connect.ServerStream[pb.Event]) error {
	sess := sessionOf(ctx)
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		// the core wipes these, and with them the request
		credentials := &api.BootstrapCredentials{PrivateKey: r.GetPrivateKey(), Passphrase: r.GetPassphrase(), Password: r.GetPassword()}
		if r.GetUseAgent() {
			credentials.UseAgent, credentials.Agent = true, agent{o}
		}
		var in api.HostInspection
		err := o.progress(func(p chan<- api.ProgressAccount) (err error) {
			in, err = h.s.service.InspectHost(ctx, o, p, r.GetConnector(), r.GetHost(), int(r.GetPort()), r.GetUsername(), credentials)
			return err
		})
		if err != nil {
			return nil, err
		}
		sess.keepOnboarding(in.Id)
		return &pb.Result{Value: &pb.Result_Inspection{Inspection: rpc.FromHostInspection(in)}}, nil
	})
}

func (h *handler) ProbeOnboarding(ctx context.Context, r *pb.ProbeOnboardingRequest, stream *connect.ServerStream[pb.Event]) error {
	id := api.OnboardingId(r.GetId())
	known := sessionOf(ctx).hasOnboarding(id)
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		if !known {
			return nil, i18n.NewError("errors.client.onboarding_not_found")
		}
		var probe api.OnboardingProbe
		err := o.progress(func(p chan<- api.ProgressAccount) (err error) {
			probe, err = h.s.service.ProbeOnboarding(ctx, o, p, id)
			return err
		})
		return &pb.Result{Value: &pb.Result_Probe{Probe: rpc.FromOnboardingProbe(probe)}}, err
	})
}

func (h *handler) OnboardAccount(ctx context.Context, r *pb.OnboardAccountRequest, stream *connect.ServerStream[pb.Event]) error {
	id, sess := api.OnboardingId(r.GetId()), sessionOf(ctx)
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		if !sess.hasOnboarding(id) {
			return nil, i18n.NewError("errors.client.onboarding_not_found")
		}
		var a api.Account
		err := o.progress(func(p chan<- api.ProgressAccount) (err error) {
			a, err = h.s.service.OnboardAccount(ctx, p, id, r.GetDescription(), r.GetTags(), rpc.ToIds[int](r.GetSelectedKeys()))
			return err
		})
		if err == nil {
			// after some errors, such as a bad tag, it can be tried again
			sess.dropOnboarding(id)
		}
		return &pb.Result{Value: &pb.Result_Account{Account: rpc.FromAccount(a)}}, err
	})
}

func (h *handler) DecommissionAccount(ctx context.Context, r *pb.DecommissionAccountRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.progress(func(p chan<- api.ProgressAccount) error {
			return h.s.service.DecommissionAccount(ctx, o, p, api.AccountId(r.GetId()), r.GetForce())
		})
	})
}

func (h *handler) RotateAccountKey(ctx context.Context, r *pb.RotateAccountKeyRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.progress(func(p chan<- api.ProgressAccount) error {
			return h.s.service.RotateAccountKey(ctx, o, p, api.AccountId(r.GetId()), r.GetKeyType())
		})
	})
}

func (h *handler) RotateAccountKeys(ctx context.Context, r *pb.RotateAccountKeysRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.accountsProgress(func(p chan<- api.ProgressAccounts) error {
			return h.s.service.RotateAccountKeys(ctx, o, p, r.GetKeyType(), rpc.ToIds[api.AccountId](r.GetIds())...)
		})
	})
}

func (h *handler) ProbeAccount(ctx context.Context, r *pb.ProbeAccountRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		var is []api.HostInfo
		err := o.progress(func(p chan<- api.ProgressAccount) (err error) {
			is, err = h.s.service.ProbeAccount(ctx, o, p, api.AccountId(r.GetId()))
			return err
		})
		return &pb.Result{Value: &pb.Result_HostInfos{HostInfos: fromHostInfos(is)}}, err
	})
}

func (h *handler) CreateAccountTransfer(ctx context.Context, r *pb.CreateAccountTransferRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.progress(func(p chan<- api.ProgressAccount) error {
			return h.s.service.CreateAccountTransfer(ctx, o, p, api.AccountId(r.GetId()), r.GetTtl().AsDuration(), handover{o})
		})
	})
}

func (h *handler) ExportData(ctx context.Context, r *pb.ExportDataRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, o.writeAll(func(w io.Writer) error {
			return h.s.service.ExportData(ctx, w, api.ExportOptions{r.GetAudit(), rpc.ToTime(r.GetAuditSince()), int(r.GetAuditMax())})
		})
	})
}

func (h *handler) ImportData(ctx context.Context, _ *pb.ImportDataRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, o *operation) (*pb.Result, error) {
		return nil, h.s.service.ImportData(ctx, &input{o: o})
	})
}

func (h *handler) MaintainDatabase(ctx context.Context, _ *pb.MaintainDatabaseRequest, stream *connect.ServerStream[pb.Event]) error {
	return operate(ctx, stream, func(ctx context.Context, _ *operation) (*pb.Result, error) {
		return nil, h.s.service.MaintainDatabase(ctx)
	})
}

// --- Devices ---

func (h *handler) ServerFingerprint(ctx context.Context, _ *pb.ServerFingerprintRequest) (*pb.ServerFingerprintResponse, error) {
	f, err := h.s.service.ServerFingerprint(ctx)
	return one(f, err, func(f string) *pb.ServerFingerprintResponse { return &pb.ServerFingerprintResponse{Fingerprint: f} })
}

func (h *handler) ListDevices(ctx context.Context, _ *pb.ListDevicesRequest) (*pb.ListDevicesResponse, error) {
	ds, err := h.s.service.ListDevices(ctx)
	return one(ds, err, func(ds []api.Device) *pb.ListDevicesResponse {
		return &pb.ListDevicesResponse{Devices: rpc.Each(ds, rpc.FromDevice)}
	})
}

func (h *handler) AddDevice(ctx context.Context, r *pb.AddDeviceRequest) (*pb.Device, error) {
	d, err := h.s.service.AddDevice(ctx, r.GetName(), r.GetPublicKey())
	return one(d, err, rpc.FromDevice)
}

func (h *handler) LockDevice(ctx context.Context, r *pb.LockDeviceRequest) (*pb.Empty, error) {
	if err := h.s.service.LockDevice(ctx, api.DeviceId(r.GetId())); err != nil {
		return nil, err
	}
	return empty(h.s.dropRemoved(ctx))
}

func (h *handler) UnlockDevice(ctx context.Context, r *pb.UnlockDeviceRequest) (*pb.Empty, error) {
	return empty(h.s.service.UnlockDevice(ctx, api.DeviceId(r.GetId())))
}

func (h *handler) RemoveDevice(ctx context.Context, r *pb.RemoveDeviceRequest) (*pb.Empty, error) {
	if err := h.s.service.RemoveDevice(ctx, api.DeviceId(r.GetId())); err != nil {
		return nil, err
	}
	return empty(h.s.dropRemoved(ctx))
}

func (h *handler) ListDeviceAuditLogs(ctx context.Context, r *pb.ListDeviceAuditLogsRequest) (*pb.ListAuditLogsResponse, error) {
	ls, err := h.s.service.ListDeviceAuditLogs(ctx, api.DeviceId(r.GetId()), api.AuditLogId(r.GetAfter()), int(r.GetLimit()))
	return one(ls, err, func(ls []api.AuditLog) *pb.ListAuditLogsResponse {
		return &pb.ListAuditLogsResponse{Entries: rpc.Each(ls, rpc.FromAuditLog)}
	})
}

func (h *handler) DeviceActivity(ctx context.Context, r *pb.DeviceActivityRequest) (*pb.DeviceActivityResponse, error) {
	a, err := h.s.service.DeviceActivity(ctx, api.DeviceId(r.GetId()), rpc.ToTime(r.GetFrom()))
	return one(a, err, rpc.FromDeviceActivity)
}

func (h *handler) PreviewRollback(ctx context.Context, r *pb.PreviewRollbackRequest) (*pb.Rollback, error) {
	b, err := h.s.service.PreviewRollback(ctx, api.DeviceId(r.GetId()), rpc.ToTime(r.GetSince()))
	return one(b, err, rpc.FromRollback)
}

func (h *handler) RollbackDevice(ctx context.Context, r *pb.RollbackDeviceRequest) (*pb.Rollback, error) {
	b, err := h.s.service.RollbackDevice(ctx, api.DeviceId(r.GetId()), rpc.ToTime(r.GetSince()), r.GetDigest())
	if err != nil {
		return nil, err
	}
	// it may have paired others, which are gone now
	return rpc.FromRollback(b), h.s.dropRemoved(ctx)
}

func (h *handler) SetServerPassword(ctx context.Context, r *pb.SetServerPasswordRequest) (*pb.Empty, error) {
	if err := h.s.service.SetServerPassword(ctx, r.GetPassword()); err != nil {
		return nil, err
	}
	h.s.lockAll(ctx)
	h.s.mu.Lock()
	a := h.s.admin
	h.s.mu.Unlock()
	if a != nil {
		a.passkeys.passwordChanged(ctx)
	}
	return &pb.Empty{}, nil
}

func (h *handler) CreateAdminLink(ctx context.Context, _ *pb.CreateAdminLinkRequest) (*pb.AdminLink, error) {
	h.s.mu.Lock()
	a := h.s.admin
	h.s.mu.Unlock()
	if a == nil {
		return nil, api.ErrAdminOff
	}
	actor, _ := api.ActorOf(ctx)
	code, expires := a.link(actor)
	return &pb.AdminLink{Url: a.URL, Code: code, Expires: rpc.FromTime(expires)}, nil
}
