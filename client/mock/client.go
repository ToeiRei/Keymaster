// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package mock

import (
	"context"
	"io"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

type Client struct {
	Overwrites ClientOverwrites
	BaseClient client.Client
	Pre        func(method string, args map[string]any) error
}

type ClientOverwrites struct {
	// --- Lifecycle & Initialization ---
	Close           func(ctx context.Context) error
	WithTransaction func(ctx context.Context, fn func(ctx context.Context, c client.Client) error) error

	// --- PublicKey Management ---
	CreatePublicKey               func(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (client.PublicKey, error)
	GetPublicKey                  func(ctx context.Context, id client.PublicKeyId) (client.PublicKey, error)
	GetPublicKeys                 func(ctx context.Context, ids ...client.PublicKeyId) ([]client.PublicKey, error)
	ListPublicKeys                func(ctx context.Context) ([]client.PublicKey, error)
	ListPublicKeysLinkedToAccount func(ctx context.Context, accountId client.AccountId, expired bool) ([]client.PublicKey, error)
	UpdatePublicKey               func(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time) (client.PublicKey, error)
	DeletePublicKeys              func(ctx context.Context, ids ...client.PublicKeyId) error

	// --- Account Management ---
	CreateAccount                 func(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error)
	GetAccount                    func(ctx context.Context, id client.AccountId) (client.Account, error)
	GetAccounts                   func(ctx context.Context, ids ...client.AccountId) ([]client.Account, error)
	ListAccounts                  func(ctx context.Context) ([]client.Account, error)
	ListAccountsDirty             func(ctx context.Context) ([]client.Account, error)
	ListAccountsLinkedToPublicKey func(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Account, error)
	UpdateAccount                 func(ctx context.Context, id client.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error)
	DeleteAccounts                func(ctx context.Context, ids ...client.AccountId) error
	SetAccountActive              func(ctx context.Context, id client.AccountId, active bool) (client.Account, error)
	IsAccountDirty                func(ctx context.Context, account client.Account) (bool, error)

	// --- Link Management ---
	CreateLink            func(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (client.Link, error)
	GetLink               func(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId) (client.Link, error)
	ListLinks             func(ctx context.Context, expired bool) ([]client.Link, error)
	ListLinksForAccount   func(ctx context.Context, accountId client.AccountId, expired bool) ([]client.Link, error)
	ListLinksForPublicKey func(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Link, error)
	UpdateLink            func(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (client.Link, error)
	DeleteLink            func(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId) error
	SetLinksForAccount    func(ctx context.Context, accountId client.AccountId, keys map[client.PublicKeyId]time.Time) error
	SetLinksForPublicKey  func(ctx context.Context, publicKeyId client.PublicKeyId, accounts map[client.AccountId]time.Time) error

	// --- Tags & Rules ---
	SetPublicKeyAllAccounts func(ctx context.Context, id client.PublicKeyId, on bool) error
	SetPublicKeyTags        func(ctx context.Context, id client.PublicKeyId, tags []string) error
	SetAccountTags          func(ctx context.Context, id client.AccountId, tags []string) error
	ListAccountAccess       func(ctx context.Context, accountId client.AccountId) ([]client.Access, error)
	ListTags                func(ctx context.Context) ([]client.Tag, error)
	UpdateTag               func(ctx context.Context, name string, color string, description string) error
	RenameTag               func(ctx context.Context, oldName string, newName string) error
	CreateRule              func(ctx context.Context, rule client.Rule) (client.Rule, error)
	ListRules               func(ctx context.Context, expired bool) ([]client.Rule, error)
	UpdateRule              func(ctx context.Context, id client.RuleId, expiresAt time.Time) (client.Rule, error)
	DeleteRule              func(ctx context.Context, id client.RuleId) error

	// --- Deploy & Verify ---
	DeployAccount  func(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccount, accountId client.AccountId) error
	DeployAccounts func(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccounts, accountIds ...client.AccountId) error
	VerifyAccount  func(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccount, accountId client.AccountId) error
	VerifyAccounts func(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccounts, accountIds ...client.AccountId) error

	// --- Other ---
	ListAuditLogs         func(ctx context.Context, offset int, limit int) ([]client.AuditLog, error)
	ListConnectorKeys     func(ctx context.Context) ([]string, error)
	ConnectorSecretFields func(connectorKey string) ([]client.SecretField, error)
	NewBootstrapKey       func(ctx context.Context, connectorKey string) (client.BootstrapKey, error)
	InspectHost           func(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, connectorKey string, host string, port int, username string, credentials *client.BootstrapCredentials) (client.HostInspection, error)
	OnboardAccount        func(ctx context.Context, progress chan<- client.ProgressAccount, id client.OnboardingId, description string, tags []string, selectedKeys []int) (client.Account, error)
	CancelOnboarding      func(id client.OnboardingId)
	DecommissionAccount   func(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DecommissionProgressAccount, id client.AccountId, force bool) error
	RotateAccountKey      func(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, keyType string) error
	CreateAccountTransfer func(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, ttl time.Duration, w io.Writer) error
	ExportData            func(ctx context.Context, w io.Writer, opts client.ExportOptions) error
	ImportData            func(ctx context.Context, r io.Reader, full bool) error
	MaintainDatabase      func(ctx context.Context) error
}

// CreateAccountTransfer implements client.Client.
func (m *Client) CreateAccountTransfer(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, ttl time.Duration, w io.Writer) error {
	if m.Pre != nil {
		if err := m.Pre("CreateAccountTransfer", map[string]any{"ctx": ctx, "userRequester": userRequester, "progress": progress, "id": id, "ttl": ttl, "w": w}); err != nil {
			return err
		}
	}
	if m.Overwrites.CreateAccountTransfer != nil {
		return m.Overwrites.CreateAccountTransfer(ctx, userRequester, progress, id, ttl, w)
	}
	if m.BaseClient != nil {
		return m.BaseClient.CreateAccountTransfer(ctx, userRequester, progress, id, ttl, w)
	}
	panic("Client.CreateAccountTransfer not implemented")
}

// *[Client] implements [client.Client]
var _ client.Client = (*Client)(nil)

type MockOption func(*Client)

func NewClient(opts ...MockOption) *Client {
	c := &Client{}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func WitchBaseClient(base client.Client) MockOption {
	return func(mc *Client) { mc.BaseClient = base }
}

func WitchOverwrites(overwrites ClientOverwrites) MockOption {
	return func(mc *Client) { mc.Overwrites = overwrites }
}

func WitchPre(fn func(method string, args map[string]any) error) MockOption {
	return func(mc *Client) { mc.Pre = fn }
}

// --- Client implementation template ---

// func (m *Client) <MethodName>(ctx context.Context, <Args>) <ReturnValues> {
//     if m.Pre != nil {
//         err := m.Pre("<MethodName>", map[string]any{"<ArgUsername>": <ArgValue>, ...})
//         if err != nil {
//             return <ReturnValue?>, err
//         }
//     }
//     if m.Overwrites.<MethodName> != nil {
//         return m.Overwrites.<MethodName>(ctx, <Args>)
//     }
//     else if m.BaseClient != nil {
//         return m.BaseClient.<MethodName>(ctx, <Args>)
//     }
//     panic("Client.<MethodName> not implemented")
// }

// --- Lifecycle & Initialization ---

func (m *Client) Close(ctx context.Context) error {
	if m.Pre != nil {
		err := m.Pre("Close", map[string]any{"ctx": ctx})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.Close != nil {
		return m.Overwrites.Close(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.Close(ctx)
	}
	panic("Client.Close not implemented")
}

func (m *Client) WithTransaction(ctx context.Context, fn func(ctx context.Context, c client.Client) error) error {
	if m.Pre != nil {
		err := m.Pre("WithTransaction", map[string]any{"ctx": ctx, "fn": fn})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.WithTransaction != nil {
		return m.Overwrites.WithTransaction(ctx, fn)
	} else if m.BaseClient != nil {
		return m.BaseClient.WithTransaction(ctx, fn)
	}
	panic("Client.WithTransaction not implemented")
}

// --- PublicKey Management ---

func (m *Client) CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	if m.Pre != nil {
		err := m.Pre("CreatePublicKey", map[string]any{"ctx": ctx, "key": key, "comment": comment, "description": description, "expiresAt": expiresAt})
		if err != nil {
			return client.PublicKey{}, err
		}
	}
	if m.Overwrites.CreatePublicKey != nil {
		return m.Overwrites.CreatePublicKey(ctx, key, comment, description, expiresAt)
	} else if m.BaseClient != nil {
		return m.BaseClient.CreatePublicKey(ctx, key, comment, description, expiresAt)
	}
	panic("Client.CreatePublicKey not implemented")
}

func (m *Client) GetPublicKey(ctx context.Context, id client.PublicKeyId) (client.PublicKey, error) {
	if m.Pre != nil {
		err := m.Pre("GetPublicKey", map[string]any{"ctx": ctx, "id": id})
		if err != nil {
			return client.PublicKey{}, err
		}
	}
	if m.Overwrites.GetPublicKey != nil {
		return m.Overwrites.GetPublicKey(ctx, id)
	} else if m.BaseClient != nil {
		return m.BaseClient.GetPublicKey(ctx, id)
	}
	panic("Client.GetPublicKey not implemented")
}

func (m *Client) GetPublicKeys(ctx context.Context, ids ...client.PublicKeyId) ([]client.PublicKey, error) {
	if m.Pre != nil {
		err := m.Pre("GetPublicKeys", map[string]any{"ctx": ctx, "ids": ids})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.GetPublicKeys != nil {
		return m.Overwrites.GetPublicKeys(ctx, ids...)
	} else if m.BaseClient != nil {
		return m.BaseClient.GetPublicKeys(ctx, ids...)
	}
	panic("Client.GetPublicKeys not implemented")
}

func (m *Client) ListPublicKeys(ctx context.Context) ([]client.PublicKey, error) {
	if m.Pre != nil {
		err := m.Pre("ListPublicKeys", map[string]any{"ctx": ctx})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListPublicKeys != nil {
		return m.Overwrites.ListPublicKeys(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListPublicKeys(ctx)
	}
	panic("Client.ListPublicKeys not implemented")
}

func (m *Client) ListPublicKeysLinkedToAccount(ctx context.Context, accountId client.AccountId, expired bool) ([]client.PublicKey, error) {
	if m.Pre != nil {
		err := m.Pre("ListPublicKeysLinkedToAccount", map[string]any{"ctx": ctx, "accountId": accountId, "expired": expired})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListPublicKeysLinkedToAccount != nil {
		return m.Overwrites.ListPublicKeysLinkedToAccount(ctx, accountId, expired)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListPublicKeysLinkedToAccount(ctx, accountId, expired)
	}
	panic("Client.ListPublicKeysLinkedToAccount not implemented")
}

func (m *Client) UpdatePublicKey(ctx context.Context, id client.PublicKeyId, comment string, description string, expiresAt time.Time) (client.PublicKey, error) {
	if m.Pre != nil {
		err := m.Pre("UpdatePublicKey", map[string]any{"ctx": ctx, "id": id, "comment": comment, "description": description, "expiresAt": expiresAt})
		if err != nil {
			return client.PublicKey{}, err
		}
	}
	if m.Overwrites.UpdatePublicKey != nil {
		return m.Overwrites.UpdatePublicKey(ctx, id, comment, description, expiresAt)
	} else if m.BaseClient != nil {
		return m.BaseClient.UpdatePublicKey(ctx, id, comment, description, expiresAt)
	}
	panic("Client.UpdatePublicKey not implemented")
}

func (m *Client) DeletePublicKeys(ctx context.Context, ids ...client.PublicKeyId) error {
	if m.Pre != nil {
		err := m.Pre("DeletePublicKeys", map[string]any{"ctx": ctx, "ids": ids})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.DeletePublicKeys != nil {
		return m.Overwrites.DeletePublicKeys(ctx, ids...)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeletePublicKeys(ctx, ids...)
	}
	panic("Client.DeletePublicKeys not implemented")
}

// --- Account Management ---

func (m *Client) CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("CreateAccount", map[string]any{
			"ctx": ctx, "username": username, "host": host, "port": port,
			"description": description, "connectorKey": connectorKey, "connectorSecret": connectorSecret,
		})
		if err != nil {
			return client.Account{}, err
		}
	}
	if m.Overwrites.CreateAccount != nil {
		return m.Overwrites.CreateAccount(ctx, username, host, port, description, connectorKey, connectorSecret)
	} else if m.BaseClient != nil {
		return m.BaseClient.CreateAccount(ctx, username, host, port, description, connectorKey, connectorSecret)
	}
	panic("Client.CreateAccount not implemented")
}

func (m *Client) GetAccount(ctx context.Context, id client.AccountId) (client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("GetAccount", map[string]any{"ctx": ctx, "id": id})
		if err != nil {
			return client.Account{}, err
		}
	}
	if m.Overwrites.GetAccount != nil {
		return m.Overwrites.GetAccount(ctx, id)
	} else if m.BaseClient != nil {
		return m.BaseClient.GetAccount(ctx, id)
	}
	panic("Client.GetAccount not implemented")
}

func (m *Client) GetAccounts(ctx context.Context, ids ...client.AccountId) ([]client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("GetAccounts", map[string]any{"ctx": ctx, "ids": ids})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.GetAccounts != nil {
		return m.Overwrites.GetAccounts(ctx, ids...)
	} else if m.BaseClient != nil {
		return m.BaseClient.GetAccounts(ctx, ids...)
	}
	panic("Client.GetAccounts not implemented")
}

func (m *Client) ListAccounts(ctx context.Context) ([]client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("ListAccounts", map[string]any{"ctx": ctx})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListAccounts != nil {
		return m.Overwrites.ListAccounts(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListAccounts(ctx)
	}
	panic("Client.ListAccounts not implemented")
}

func (m *Client) ListAccountsDirty(ctx context.Context) ([]client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("ListAccountsDirty", map[string]any{"ctx": ctx})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListAccountsDirty != nil {
		return m.Overwrites.ListAccountsDirty(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListAccountsDirty(ctx)
	}
	panic("Client.ListAccountsDirty not implemented")
}

func (m *Client) ListAccountsLinkedToPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("ListAccountsLinkedToPublicKey", map[string]any{"ctx": ctx, "publicKeyId": publicKeyId, "expired": expired})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListAccountsLinkedToPublicKey != nil {
		return m.Overwrites.ListAccountsLinkedToPublicKey(ctx, publicKeyId, expired)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListAccountsLinkedToPublicKey(ctx, publicKeyId, expired)
	}
	panic("Client.ListAccountsLinkedToPublicKey not implemented")
}

func (m *Client) UpdateAccount(ctx context.Context, id client.AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("UpdateAccount", map[string]any{
			"ctx": ctx, "id": id, "username": username, "host": host, "port": port,
			"description": description, "connectorKey": connectorKey, "connectorSecret": connectorSecret,
		})
		if err != nil {
			return client.Account{}, err
		}
	}
	if m.Overwrites.UpdateAccount != nil {
		return m.Overwrites.UpdateAccount(ctx, id, username, host, port, description, connectorKey, connectorSecret)
	} else if m.BaseClient != nil {
		return m.BaseClient.UpdateAccount(ctx, id, username, host, port, description, connectorKey, connectorSecret)
	}
	panic("Client.UpdateAccount not implemented")
}

func (m *Client) SetAccountActive(ctx context.Context, id client.AccountId, active bool) (client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("SetAccountActive", map[string]any{"ctx": ctx, "id": id, "active": active})
		if err != nil {
			return client.Account{}, err
		}
	}
	if m.Overwrites.SetAccountActive != nil {
		return m.Overwrites.SetAccountActive(ctx, id, active)
	} else if m.BaseClient != nil {
		return m.BaseClient.SetAccountActive(ctx, id, active)
	}
	panic("Client.SetAccountActive not implemented")
}

func (m *Client) DeleteAccounts(ctx context.Context, ids ...client.AccountId) error {
	if m.Pre != nil {
		err := m.Pre("DeleteAccounts", map[string]any{"ctx": ctx, "ids": ids})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.DeleteAccounts != nil {
		return m.Overwrites.DeleteAccounts(ctx, ids...)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeleteAccounts(ctx, ids...)
	}
	panic("Client.DeleteAccounts not implemented")
}

func (m *Client) IsAccountDirty(ctx context.Context, account client.Account) (bool, error) {
	if m.Pre != nil {
		err := m.Pre("IsAccountDirty", map[string]any{"ctx": ctx, "account": account})
		if err != nil {
			return true, err
		}
	}
	if m.Overwrites.IsAccountDirty != nil {
		return m.Overwrites.IsAccountDirty(ctx, account)
	} else if m.BaseClient != nil {
		return m.BaseClient.IsAccountDirty(ctx, account)
	}
	panic("Client.IsAccountDirty not implemented")
}

// --- Link Management ---

func (m *Client) CreateLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (client.Link, error) {
	if m.Pre != nil {
		err := m.Pre("CreateLink", map[string]any{"ctx": ctx, "accountId": accountId, "publicKeyId": publicKeyId, "expiresAt": expiresAt})
		if err != nil {
			return client.Link{}, err
		}
	}
	if m.Overwrites.CreateLink != nil {
		return m.Overwrites.CreateLink(ctx, accountId, publicKeyId, expiresAt)
	} else if m.BaseClient != nil {
		return m.BaseClient.CreateLink(ctx, accountId, publicKeyId, expiresAt)
	}
	panic("Client.CreateLink not implemented")
}

func (m *Client) GetLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId) (client.Link, error) {
	if m.Pre != nil {
		err := m.Pre("GetLink", map[string]any{"ctx": ctx, "accountId": accountId, "publicKeyId": publicKeyId})
		if err != nil {
			return client.Link{}, err
		}
	}
	if m.Overwrites.GetLink != nil {
		return m.Overwrites.GetLink(ctx, accountId, publicKeyId)
	} else if m.BaseClient != nil {
		return m.BaseClient.GetLink(ctx, accountId, publicKeyId)
	}
	panic("Client.GetLink not implemented")
}

func (m *Client) ListLinks(ctx context.Context, expired bool) ([]client.Link, error) {
	if m.Pre != nil {
		if err := m.Pre("ListLinks", map[string]any{"ctx": ctx, "expired": expired}); err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListLinks != nil {
		return m.Overwrites.ListLinks(ctx, expired)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListLinks(ctx, expired)
	}
	panic("Client.ListLinks not implemented")
}

func (m *Client) ListLinksForAccount(ctx context.Context, accountId client.AccountId, expired bool) ([]client.Link, error) {
	if m.Pre != nil {
		err := m.Pre("ListLinksForAccount", map[string]any{"ctx": ctx, "accountId": accountId, "expired": expired})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListLinksForAccount != nil {
		return m.Overwrites.ListLinksForAccount(ctx, accountId, expired)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListLinksForAccount(ctx, accountId, expired)
	}
	panic("Client.ListLinksForAccount not implemented")
}

func (m *Client) ListLinksForPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, expired bool) ([]client.Link, error) {
	if m.Pre != nil {
		err := m.Pre("ListLinksForPublicKey", map[string]any{"ctx": ctx, "publicKeyId": publicKeyId, "expired": expired})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ListLinksForPublicKey != nil {
		return m.Overwrites.ListLinksForPublicKey(ctx, publicKeyId, expired)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListLinksForPublicKey(ctx, publicKeyId, expired)
	}
	panic("Client.ListLinksForPublicKey not implemented")
}

func (m *Client) UpdateLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (client.Link, error) {
	if m.Pre != nil {
		err := m.Pre("UpdateLink", map[string]any{"ctx": ctx, "accountId": accountId, "publicKeyId": publicKeyId, "expiresAt": expiresAt})
		if err != nil {
			return client.Link{}, err
		}
	}
	if m.Overwrites.UpdateLink != nil {
		return m.Overwrites.UpdateLink(ctx, accountId, publicKeyId, expiresAt)
	} else if m.BaseClient != nil {
		return m.BaseClient.UpdateLink(ctx, accountId, publicKeyId, expiresAt)
	}
	panic("Client.UpdateLink not implemented")
}

func (m *Client) DeleteLink(ctx context.Context, accountId client.AccountId, publicKeyId client.PublicKeyId) error {
	if m.Pre != nil {
		err := m.Pre("DeleteLink", map[string]any{"ctx": ctx, "accountId": accountId, "publicKeyId": publicKeyId})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.DeleteLink != nil {
		return m.Overwrites.DeleteLink(ctx, accountId, publicKeyId)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeleteLink(ctx, accountId, publicKeyId)
	}
	panic("Client.DeleteLink not implemented")
}

func (m *Client) SetLinksForAccount(ctx context.Context, accountId client.AccountId, keys map[client.PublicKeyId]time.Time) error {
	if m.Pre != nil {
		err := m.Pre("SetLinksForAccount", map[string]any{"ctx": ctx, "accountId": accountId, "keys": keys})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.SetLinksForAccount != nil {
		return m.Overwrites.SetLinksForAccount(ctx, accountId, keys)
	} else if m.BaseClient != nil {
		return m.BaseClient.SetLinksForAccount(ctx, accountId, keys)
	}
	panic("Client.SetLinksForAccount not implemented")
}

func (m *Client) SetLinksForPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, accounts map[client.AccountId]time.Time) error {
	if m.Pre != nil {
		err := m.Pre("SetLinksForPublicKey", map[string]any{"ctx": ctx, "publicKeyId": publicKeyId, "accounts": accounts})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.SetLinksForPublicKey != nil {
		return m.Overwrites.SetLinksForPublicKey(ctx, publicKeyId, accounts)
	} else if m.BaseClient != nil {
		return m.BaseClient.SetLinksForPublicKey(ctx, publicKeyId, accounts)
	}
	panic("Client.SetLinksForPublicKey not implemented")
}

// --- Deploy & Verify ---

func (m *Client) DeployAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccount, accountId client.AccountId) error {
	if m.Pre != nil {
		err := m.Pre("DeployAccount", map[string]any{"ctx": ctx, "userRequester": userRequester, "accountId": accountId})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.DeployAccount != nil {
		return m.Overwrites.DeployAccount(ctx, userRequester, progress, accountId)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeployAccount(ctx, userRequester, progress, accountId)
	}
	panic("Client.DeployAccount not implemented")
}

func (m *Client) DeployAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DeployProgressAccounts, accountIds ...client.AccountId) error {
	if m.Pre != nil {
		err := m.Pre("DeployAccounts", map[string]any{"ctx": ctx, "userRequester": userRequester, "accountIds": accountIds})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.DeployAccounts != nil {
		return m.Overwrites.DeployAccounts(ctx, userRequester, progress, accountIds...)
	} else if m.BaseClient != nil {
		return m.BaseClient.DeployAccounts(ctx, userRequester, progress, accountIds...)
	}
	panic("Client.DeployAccounts not implemented")
}

func (m *Client) VerifyAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccount, accountId client.AccountId) error {
	if m.Pre != nil {
		err := m.Pre("VerifyAccount", map[string]any{"ctx": ctx, "userRequester": userRequester, "accountId": accountId})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.VerifyAccount != nil {
		return m.Overwrites.VerifyAccount(ctx, userRequester, progress, accountId)
	} else if m.BaseClient != nil {
		return m.BaseClient.VerifyAccount(ctx, userRequester, progress, accountId)
	}
	panic("Client.VerifyAccount not implemented")
}

func (m *Client) VerifyAccounts(ctx context.Context, userRequester client.UserRequester, progress chan<- client.VerifyProgressAccounts, accountIds ...client.AccountId) error {
	if m.Pre != nil {
		err := m.Pre("VerifyAccounts", map[string]any{"ctx": ctx, "userRequester": userRequester, "accountIds": accountIds})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.VerifyAccounts != nil {
		return m.Overwrites.VerifyAccounts(ctx, userRequester, progress, accountIds...)
	} else if m.BaseClient != nil {
		return m.BaseClient.VerifyAccounts(ctx, userRequester, progress, accountIds...)
	}
	panic("Client.VerifyAccounts not implemented")
}

// --- Other ---

func (m *Client) ListAuditLogs(ctx context.Context, offset int, limit int) ([]client.AuditLog, error) {
	if m.Pre != nil {
		err := m.Pre("ListAuditLogs", map[string]any{"ctx": ctx, "offset": offset, "limit": limit})
		if err != nil {
			return nil, nil
		}
	}
	if m.Overwrites.ListAuditLogs != nil {
		return m.Overwrites.ListAuditLogs(ctx, offset, limit)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListAuditLogs(ctx, offset, limit)
	}
	panic("Client.ListAuditLogs not implemented")
}

func (m *Client) ListConnectorKeys(ctx context.Context) ([]string, error) {
	if m.Pre != nil {
		err := m.Pre("ListConnectorKeys", map[string]any{"ctx": ctx})
		if err != nil {
			return nil, nil
		}
	}
	if m.Overwrites.ListConnectorKeys != nil {
		return m.Overwrites.ListConnectorKeys(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.ListConnectorKeys(ctx)
	}
	panic("Client.ListConnectorKeys not implemented")
}

func (m *Client) ConnectorSecretFields(connectorKey string) ([]client.SecretField, error) {
	if m.Pre != nil {
		err := m.Pre("ConnectorSecretFields", map[string]any{"connectorKey": connectorKey})
		if err != nil {
			return nil, err
		}
	}
	if m.Overwrites.ConnectorSecretFields != nil {
		return m.Overwrites.ConnectorSecretFields(connectorKey)
	} else if m.BaseClient != nil {
		return m.BaseClient.ConnectorSecretFields(connectorKey)
	}
	panic("Client.ConnectorSecretFields not implemented")
}

func (m *Client) NewBootstrapKey(ctx context.Context, connectorKey string) (client.BootstrapKey, error) {
	if m.Pre != nil {
		err := m.Pre("NewBootstrapKey", map[string]any{"ctx": ctx, "connectorKey": connectorKey})
		if err != nil {
			return client.BootstrapKey{}, err
		}
	}
	if m.Overwrites.NewBootstrapKey != nil {
		return m.Overwrites.NewBootstrapKey(ctx, connectorKey)
	} else if m.BaseClient != nil {
		return m.BaseClient.NewBootstrapKey(ctx, connectorKey)
	}
	panic("Client.NewBootstrapKey not implemented")
}

func (m *Client) InspectHost(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, connectorKey string, host string, port int, username string, credentials *client.BootstrapCredentials) (client.HostInspection, error) {
	if m.Pre != nil {
		err := m.Pre("InspectHost", map[string]any{"ctx": ctx, "userRequester": userRequester, "progress": progress, "connectorKey": connectorKey, "host": host, "port": port, "username": username})
		if err != nil {
			return client.HostInspection{}, err
		}
	}
	if m.Overwrites.InspectHost != nil {
		return m.Overwrites.InspectHost(ctx, userRequester, progress, connectorKey, host, port, username, credentials)
	} else if m.BaseClient != nil {
		return m.BaseClient.InspectHost(ctx, userRequester, progress, connectorKey, host, port, username, credentials)
	}
	panic("Client.InspectHost not implemented")
}

func (m *Client) OnboardAccount(ctx context.Context, progress chan<- client.ProgressAccount, id client.OnboardingId, description string, tags []string, selectedKeys []int) (client.Account, error) {
	if m.Pre != nil {
		err := m.Pre("OnboardAccount", map[string]any{"ctx": ctx, "progress": progress, "id": id, "description": description, "tags": tags, "selectedKeys": selectedKeys})
		if err != nil {
			return client.Account{}, err
		}
	}
	if m.Overwrites.OnboardAccount != nil {
		return m.Overwrites.OnboardAccount(ctx, progress, id, description, tags, selectedKeys)
	} else if m.BaseClient != nil {
		return m.BaseClient.OnboardAccount(ctx, progress, id, description, tags, selectedKeys)
	}
	panic("Client.OnboardAccount not implemented")
}

func (m *Client) CancelOnboarding(id client.OnboardingId) {
	if m.Pre != nil {
		if err := m.Pre("CancelOnboarding", map[string]any{"id": id}); err != nil {
			return
		}
	}
	if m.Overwrites.CancelOnboarding != nil {
		m.Overwrites.CancelOnboarding(id)
	} else if m.BaseClient != nil {
		m.BaseClient.CancelOnboarding(id)
	} else {
		panic("Client.CancelOnboarding not implemented")
	}
}

func (m *Client) DecommissionAccount(ctx context.Context, userRequester client.UserRequester, progress chan<- client.DecommissionProgressAccount, id client.AccountId, force bool) error {
	if m.Pre != nil {
		err := m.Pre("DecommissionAccount", map[string]any{"ctx": ctx, "userRequester": userRequester, "progress": progress, "id": id, "force": force})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.DecommissionAccount != nil {
		return m.Overwrites.DecommissionAccount(ctx, userRequester, progress, id, force)
	} else if m.BaseClient != nil {
		return m.BaseClient.DecommissionAccount(ctx, userRequester, progress, id, force)
	}
	panic("Client.DecommissionAccount not implemented")
}

func (m *Client) RotateAccountKey(ctx context.Context, userRequester client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
	if m.Pre != nil {
		err := m.Pre("RotateAccountKey", map[string]any{"ctx": ctx, "userRequester": userRequester, "progress": progress, "id": id, "keyType": keyType})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.RotateAccountKey != nil {
		return m.Overwrites.RotateAccountKey(ctx, userRequester, progress, id, keyType)
	} else if m.BaseClient != nil {
		return m.BaseClient.RotateAccountKey(ctx, userRequester, progress, id, keyType)
	}
	panic("Client.RotateAccountKey not implemented")
}

func (m *Client) ExportData(ctx context.Context, w io.Writer, opts client.ExportOptions) error {
	if m.Pre != nil {
		err := m.Pre("ExportData", map[string]any{"ctx": ctx, "w": w, "opts": opts})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.ExportData != nil {
		return m.Overwrites.ExportData(ctx, w, opts)
	} else if m.BaseClient != nil {
		return m.BaseClient.ExportData(ctx, w, opts)
	}
	panic("Client.ExportData not implemented")
}

func (m *Client) ImportData(ctx context.Context, r io.Reader, full bool) error {
	if m.Pre != nil {
		err := m.Pre("ImportData", map[string]any{"ctx": ctx, "r": r, "full": full})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.ImportData != nil {
		return m.Overwrites.ImportData(ctx, r, full)
	} else if m.BaseClient != nil {
		return m.BaseClient.ImportData(ctx, r, full)
	}
	panic("Client.ImportData not implemented")
}

func (m *Client) MaintainDatabase(ctx context.Context) error {
	if m.Pre != nil {
		err := m.Pre("MaintainDatabase", map[string]any{"ctx": ctx})
		if err != nil {
			return err
		}
	}
	if m.Overwrites.MaintainDatabase != nil {
		return m.Overwrites.MaintainDatabase(ctx)
	} else if m.BaseClient != nil {
		return m.BaseClient.MaintainDatabase(ctx)
	}
	panic("Client.MaintainDatabase not implemented")
}
