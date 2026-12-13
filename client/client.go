// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
)

// DefaultTransferTTL is how long a transfer key stays valid unless the caller
// asks for another lifetime; MaxTransferTTL bounds what may be asked for.
const (
	DefaultTransferTTL = 24 * time.Hour
	MaxTransferTTL     = 30 * 24 * time.Hour
)

type Client interface {
	// --- Lifecycle & Initialization ---

	Close(ctx context.Context) error

	WithTransaction(ctx context.Context, fn func(ctx context.Context, c Client) error) error

	// --- PublicKey Management ---

	CreatePublicKey(ctx context.Context, key string, comment string, description string, isGlobal bool, expiresAt time.Time) (PublicKey, error)

	GetPublicKey(ctx context.Context, id PublicKeyId) (PublicKey, error)

	GetPublicKeys(ctx context.Context, ids ...PublicKeyId) ([]PublicKey, error)

	ListPublicKeys(ctx context.Context) ([]PublicKey, error)
	ListPublicKeysLinkedToAccount(ctx context.Context, accountId AccountId, expired bool) ([]PublicKey, error)

	UpdatePublicKey(ctx context.Context, id PublicKeyId, comment string, description string, isGlobal bool, expiresAt time.Time) (PublicKey, error)

	DeletePublicKeys(ctx context.Context, ids ...PublicKeyId) error

	// --- Account Management ---

	CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (Account, error)

	GetAccount(ctx context.Context, id AccountId) (Account, error)

	GetAccounts(ctx context.Context, ids ...AccountId) ([]Account, error)

	ListAccounts(ctx context.Context) ([]Account, error)
	ListAccountsDirty(ctx context.Context) ([]Account, error)
	ListAccountsLinkedToPublicKey(ctx context.Context, publicKeyId PublicKeyId, expired bool) ([]Account, error)

	UpdateAccount(ctx context.Context, id AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (Account, error)

	// SetAccountActive enables or disables an account. Inactive accounts are
	// kept but excluded from ListAccountsDirty, so bulk deploys skip them.
	SetAccountActive(ctx context.Context, id AccountId, active bool) (Account, error)

	DeleteAccounts(ctx context.Context, ids ...AccountId) error

	IsAccountDirty(ctx context.Context, account Account) (bool, error)

	// --- Link Management ---

	CreateLink(ctx context.Context, accountId AccountId, publicKeyId PublicKeyId, expiresAt time.Time) (Link, error)

	GetLink(ctx context.Context, accountId AccountId, publicKeyId PublicKeyId) (Link, error)

	// ListLinks returns all links, including expired links when expired is true.
	ListLinks(ctx context.Context, expired bool) ([]Link, error)
	ListLinksForAccount(ctx context.Context, accountId AccountId, expired bool) ([]Link, error)
	ListLinksForPublicKey(ctx context.Context, publicKeyId PublicKeyId, expired bool) ([]Link, error)

	UpdateLink(ctx context.Context, accountId AccountId, publicKeyId PublicKeyId, expiresAt time.Time) (Link, error)

	DeleteLink(ctx context.Context, accountId AccountId, publicKeyId PublicKeyId) error

	// SetLinksForAccount makes keys the links of account in one transaction:
	// links to other keys are deleted, the others created or given their
	// expiry, with an audit entry per change like CreateLink, UpdateLink and
	// DeleteLink. The zero time never expires.
	SetLinksForAccount(ctx context.Context, accountId AccountId, keys map[PublicKeyId]time.Time) error
	// SetLinksForPublicKey is SetLinksForAccount for the accounts of a key.
	SetLinksForPublicKey(ctx context.Context, publicKeyId PublicKeyId, accounts map[AccountId]time.Time) error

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

	// NewBootstrapKey generates a throwaway key for taking over a host by hand:
	// the user adds AuthorizedKey to the host's authorized_keys and then calls
	// InspectHost with PrivateKey as the credential. Nothing is stored; onboarding
	// replaces the throwaway key on the host with a fresh one.
	NewBootstrapKey(ctx context.Context, connectorKey string) (BootstrapKey, error)

	// InspectHost starts onboarding (adding) a host: it trusts the host key,
	// logs in with the temporary credentials and reads the keys that are already
	// authorized there. Nothing on the host changes. The credentials are wiped
	// before it returns. The returned session stays open (and holds the
	// connection) until OnboardAccount or CancelOnboarding, or for at most
	// fifteen minutes. The caller owns progress and must close it.
	InspectHost(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccount, connectorKey string, host string, port int, username string, credentials *BootstrapCredentials) (HostInspection, error)

	// OnboardAccount finishes an inspected onboarding: it imports the selected
	// keys (indexes into HostInspection.Keys) as public keys linked to the new
	// account, generates the account's own key, writes the managed
	// authorized_keys and records its hash. The session is closed afterwards,
	// whether it succeeds or not. The caller owns progress and must close it.
	OnboardAccount(ctx context.Context, progress chan<- ProgressAccount, id OnboardingId, description string, selectedKeys []int) (Account, error)

	// CancelOnboarding closes an inspected session without changing anything.
	// Unknown ids are ignored.
	CancelOnboarding(id OnboardingId)

	// DecommissionAccount removes Keymaster from the account's target (its
	// header and system key; other keys stay) and then deletes the account.
	// With force the account is deleted even when the target cannot be
	// cleaned up, e.g. because it is gone. The caller owns progress and must
	// close it. Deleting an account without touching its target is
	// DeleteAccounts.
	DecommissionAccount(ctx context.Context, userRequester UserRequester, progress chan<- DecommissionProgressAccount, id AccountId, force bool) error

	// RotateAccountKey replaces the key Keymaster uses to reach the account's
	// target. The new key is installed next to the old one and proven to log
	// in, then stored, then a deploy with it removes the old key. If storing
	// fails the new key is removed again; if the final deploy fails the account
	// stays dirty with both keys working until the next deploy. keyType names
	// the type of the new key; empty keeps the current type if possible. The
	// caller owns progress and must close it.
	RotateAccountKey(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccount, id AccountId, keyType string) error

	// CreateAccountTransfer installs a temporary access key, writes its private
	// key to w, and deactivates the source account. The key expires on the
	// target after ttl (0 < ttl <= MaxTransferTTL), even if it is never removed.
	// If writing or deactivation fails it attempts to remove the temporary key.
	// The caller must protect the output and close the progress channel.
	CreateAccountTransfer(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccount, id AccountId, ttl time.Duration, w io.Writer) error

	// ExportData writes a JSON snapshot of all public keys, accounts (including
	// their connector secrets, so protect the output) and links to w; opts
	// add the audit log.
	ExportData(ctx context.Context, w io.Writer, opts ExportOptions) error

	// ImportData restores a snapshot written by ExportData. Without full it only
	// adds what does not exist yet (keys by algorithm and data, accounts by user
	// and host, links by pair) and keeps the current data and audit log. With
	// full it first wipes all keys, accounts and links and restores the
	// snapshot with its ids; a snapshot with an audit log replaces the audit
	// log too. Either way it is applied in one transaction.
	ImportData(ctx context.Context, r io.Reader, full bool) error

	// MaintainDatabase runs the database engine's housekeeping (e.g. VACUUM).
	MaintainDatabase(ctx context.Context) error
}

// id is a local identifier type used by the client API.
type id = int

// PublicKey represents a public key record.
type PublicKeyId id
type PublicKey struct {
	Id          PublicKeyId
	Algorithm   string
	Data        string
	Comment     string
	Description string
	IsGlobal    bool
	ExpiresAt   time.Time
}

// Account represents an account on a target host.
type AccountId id
type Account struct {
	Id       AccountId
	Username string
	Host     string
	Port     int
	// Description is free text saying what the host is, for humans.
	Description     string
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

// ExportOptions chooses what ExportData writes besides keys, accounts and
// links.
type ExportOptions struct {
	// Audit includes the audit log, trimmed by the fields below.
	Audit bool
	// AuditSince leaves out entries older than it; zero keeps all.
	AuditSince time.Time
	// AuditMax keeps only the newest that many entries; 0 keeps all.
	AuditMax int
}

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
	BootstrapCredentials        = connector.BootstrapCredentials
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

// OnboardingId identifies an inspected host that is waiting to be onboarded.
type OnboardingId id

// BootstrapKey is a throwaway key pair for taking over a host by hand.
type BootstrapKey struct {
	PrivateKey    []byte
	AuthorizedKey string
}

// HostInspection is what InspectHost found on a host.
type HostInspection struct {
	Id OnboardingId
	// Keys already authorized on the host; their Id is unset.
	Keys []PublicKey
	// Skipped lines cannot be imported (e.g. keys with restricting options) and
	// are dropped by OnboardAccount.
	Skipped []string
}

// DecommisionTargetProgress reports progress for target decommissioning.
type DecommisionTargetProgress struct {
	Percent float64
	// ...
}
