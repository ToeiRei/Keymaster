// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/toeirei/keymaster/connector"
)

type Client interface {
	// --- Lifecycle & Initialization ---

	Close(ctx context.Context) error

	WithTransaction(ctx context.Context, fn func(ctx context.Context, c Client) error) error

	// --- PublicKey Management ---

	CreatePublicKey(ctx context.Context, key string, comment string, isGlobal bool, expiresAt time.Time) (PublicKey, error)

	GetPublicKey(ctx context.Context, id PublicKeyId) (PublicKey, error)

	GetPublicKeys(ctx context.Context, ids ...PublicKeyId) ([]PublicKey, error)

	ListPublicKeys(ctx context.Context) ([]PublicKey, error)
	ListPublicKeysLinkedToAccount(ctx context.Context, accountId AccountId, expired bool) ([]PublicKey, error)

	UpdatePublicKey(ctx context.Context, id PublicKeyId, comment string, isGlobal bool, expiresAt time.Time) (PublicKey, error)

	DeletePublicKeys(ctx context.Context, ids ...PublicKeyId) error

	// --- Account Management ---

	CreateAccount(ctx context.Context, username string, host string, port int, connectorKey string, connectorSecret map[string]string) (Account, error)

	GetAccount(ctx context.Context, id AccountId) (Account, error)

	GetAccounts(ctx context.Context, ids ...AccountId) ([]Account, error)

	ListAccounts(ctx context.Context) ([]Account, error)
	ListAccountsDirty(ctx context.Context) ([]Account, error)
	ListAccountsLinkedToPublicKey(ctx context.Context, publicKeyId PublicKeyId, expired bool) ([]Account, error)

	UpdateAccount(ctx context.Context, id AccountId, username string, host string, port int, connectorKey string, connectorSecret map[string]string) (Account, error)

	// SetAccountActive enables or disables an account. Inactive accounts are
	// kept but excluded from ListAccountsDirty, so bulk deploys skip them.
	SetAccountActive(ctx context.Context, id AccountId, active bool) (Account, error)

	DeleteAccounts(ctx context.Context, ids ...AccountId) error

	IsAccountDirty(ctx context.Context, account Account) (bool, error)

	// --- Link Management ---

	CreateLink(ctx context.Context, accountId AccountId, publicKeyId PublicKeyId, expiresAt time.Time) (Link, error)

	GetLink(ctx context.Context, accountId AccountId, publicKeyId PublicKeyId) (Link, error)

	ListLinksForAccount(ctx context.Context, accountId AccountId, expired bool) ([]Link, error)
	ListLinksForPublicKey(ctx context.Context, publicKeyId PublicKeyId, expired bool) ([]Link, error)

	UpdateLink(ctx context.Context, accountId AccountId, publicKeyId PublicKeyId, expiresAt time.Time) (Link, error)

	DeleteLink(ctx context.Context, accountId AccountId, publicKeyId PublicKeyId) error

	// --- Deploy & Verify ---

	DeployAccount(ctx context.Context, userRequester UserRequester, progress chan<- DeployProgressAccount, accountId AccountId) error

	DeployAccounts(ctx context.Context, userRequester UserRequester, progress chan<- DeployProgressAccounts, accountIds ...AccountId) error

	VerifyAccount(ctx context.Context, userRequester UserRequester, progress chan<- VerifyProgressAccount, accountId AccountId) error

	VerifyAccounts(ctx context.Context, userRequester UserRequester, progress chan<- VerifyProgressAccounts, accountIds ...AccountId) error

	// --- Other ---

	ListAuditLogs(ctx context.Context, offset int, limit int) ([]AuditLog, error)

	ListConnectorKeys(ctx context.Context) ([]string, error)

	// ConnectorSecretFields describes the secret a connector expects, with empty
	// values: the blank template for a new account.
	ConnectorSecretFields(connectorKey string) ([]SecretField, error)

	OnboardHost(ctx context.Context, host string, port int /* , gateway string, plugin string */, accountUsername string, deploymentKey string) (chan OnboardHostProgress, error)

	// DecommissionAccount removes Keymaster from the account's target (its
	// header and system key; other keys stay) and then deletes the account.
	// With force the account is deleted even when the target cannot be
	// cleaned up, e.g. because it is gone. The caller owns progress and must
	// close it. Deleting an account without touching its target is
	// DeleteAccounts.
	DecommissionAccount(ctx context.Context, userRequester UserRequester, progress chan<- DecommissionProgressAccount, id AccountId, force bool) error
}

// id is a local identifier type used by the client API.
type id = int

// PublicKey represents a public key record.
type PublicKeyId id
type PublicKey struct {
	Id        PublicKeyId
	Algorithm string
	Data      string
	Comment   string
	IsGlobal  bool
	ExpiresAt time.Time
}

// Account represents an account on a target host.
type AccountId id
type Account struct {
	Id              AccountId
	Username        string
	Host            string
	Port            int
	Serial          int
	Connector       string // ssh, cisco, ...
	ConnectorSecret connector.Secret
	IsActive        bool
}

func (a Account) String() string {
	return fmt.Sprintf("%s %s@%s:%d", a.Connector, a.Username, a.Host, a.Port)
}

type Link struct {
	AccountId   AccountId
	PublicKeyId PublicKeyId
	ExpiresAt   time.Time
}

type AuditLogId id
type AuditLog struct {
	Id        AuditLogId
	Timestamp time.Time
	Action    string
	Details   AuditLogDetails
	Metadata  AuditLogMetadata
}
type AuditLogDetail struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type AuditLogDetails []AuditLogDetail
type AuditLogMetadata struct {
	Hostname string
	Hostuser string
	Referer  string
}

func escapeAuditLogDetailStr(str string) string {
	// escape string if it containes spaces or "
	if strings.ContainsAny(str, "\" ") {
		return "\"" + strings.ReplaceAll(str, "\"", "\\\"") + "\""
	}
	return str
}

func (a AuditLogDetail) String() string {
	return escapeAuditLogDetailStr(a.Key) + "=" + escapeAuditLogDetailStr(a.Value)
}

func (a AuditLogDetails) String() string {
	strs := make([]string, 0, len(a))
	for _, d := range a {
		strs = append(strs, d.String())
	}

	return strings.Join(strs, " ")
}

func (a AuditLogMetadata) String() string {
	return fmt.Sprintf("%s %s@%s", a.Referer, a.Hostuser, a.Hostname)
}

type (
	ProgressAccount             = connector.Progress
	DeployProgressAccount       = ProgressAccount
	VerifyProgressAccount       = ProgressAccount
	DecommissionProgressAccount = ProgressAccount
	DeployProgressAccounts      = ProgressAccounts
	VerifyProgressAccounts      = ProgressAccounts
	UserRequester               = connector.UserRequester
	SecretField                 = connector.SecretField
)

type ProgressAccountWithError struct {
	ProgressAccount
	Err error
}

type ProgressAccounts struct {
	Accounts map[AccountId]*ProgressAccountWithError
}

func (dp ProgressAccounts) Progress() float64 {
	var total float64
	for _, dap := range dp.Accounts {
		total += dap.Progress
	}

	return total / float64(len(dp.Accounts))
}

// OnboardHostProgress reports progress during host onboarding.
type OnboardHostProgress struct {
	Percent float64
	// ...
}

// DecommisionTargetProgress reports progress for target decommissioning.
type DecommisionTargetProgress struct {
	Percent float64
	// ...
}
