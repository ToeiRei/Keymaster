// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package api is the contract between the core, the server and its clients:
// the [Service] interface, the records it works with and the rules both sides
// share. It does no I/O of its own. Frontends use it through package client.
package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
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

// Service is what Keymaster can do. The core implements it on a database;
// clients offer it to the frontends.
type Service interface {
	// --- Lifecycle & Initialization ---

	Close(ctx context.Context) error

	// --- PublicKey Management ---

	CreatePublicKey(ctx context.Context, key string, comment string, description string, expiresAt time.Time) (PublicKey, error)

	GetPublicKey(ctx context.Context, id PublicKeyId) (PublicKey, error)

	GetPublicKeys(ctx context.Context, ids ...PublicKeyId) ([]PublicKey, error)

	ListPublicKeys(ctx context.Context) ([]PublicKey, error)
	// ListAccountKeys returns the keys that reach the account
	// through rules (see ListAccountAccess); with expired, also through
	// expired ones and expired keys.
	ListAccountKeys(ctx context.Context, accountId AccountId, expired bool) ([]PublicKey, error)

	UpdatePublicKey(ctx context.Context, id PublicKeyId, comment string, description string, expiresAt time.Time) (PublicKey, error)

	// DeletePublicKeys deletes the keys with their tags and the rules naming
	// them, in one transaction.
	DeletePublicKeys(ctx context.Context, ids ...PublicKeyId) error

	// SetPublicKeyTags makes tags (normalized, see NormalizeTag) the key's
	// tags in one transaction, with one audit entry naming the added and
	// removed tags; none when nothing changes.
	SetPublicKeyTags(ctx context.Context, id PublicKeyId, tags []string) error

	// AddPublicKey stores k with its tags and, if asked, the rule for all
	// accounts, in one transaction. Each part writes its own audit entry.
	AddPublicKey(ctx context.Context, k NewPublicKey) (PublicKey, error)

	// EditPublicKey is UpdatePublicKey and SetPublicKeyTags in one
	// transaction.
	EditPublicKey(ctx context.Context, id PublicKeyId, comment string, description string, expiresAt time.Time, tags []string) (PublicKey, error)

	// ChangeKeyTags adds and removes tags on keys in one transaction, on top
	// of the tags they have by then. A key that is gone is skipped; one whose
	// tags stay the same gets no audit entry. A tag in both add and remove is
	// an error.
	ChangeKeyTags(ctx context.Context, ids []PublicKeyId, add []string, remove []string) error

	// --- Account Management ---

	// CreateAccount adds an account. Accounts are unique by user, host and
	// port; the port is between 1 and 65535.
	CreateAccount(ctx context.Context, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (Account, error)

	GetAccount(ctx context.Context, id AccountId) (Account, error)

	GetAccounts(ctx context.Context, ids ...AccountId) ([]Account, error)

	ListAccounts(ctx context.Context) ([]Account, error)
	ListAccountsDirty(ctx context.Context) ([]Account, error)
	// ListKeyAccounts returns the accounts the key reaches
	// through rules; with expired, also through expired ones and while the
	// key itself is expired.
	ListKeyAccounts(ctx context.Context, publicKeyId PublicKeyId, expired bool) ([]Account, error)

	// ListAccountAccess returns the keys that reach the account now, each
	// with its effective expiry and the rules it comes through.
	ListAccountAccess(ctx context.Context, accountId AccountId) ([]Access, error)

	// AccountHostInfo describes the target as of the last login, nil if
	// unknown. Reads stored data only; not audited.
	AccountHostInfo(ctx context.Context, id AccountId) ([]HostInfo, error)

	// ListServers groups accounts by server software, most accounts first,
	// unknown last. Reads stored data only; not audited.
	ListServers(ctx context.Context) ([]Server, error)

	// ListAccountHealth describes every account's host and what to look at,
	// sorted by account id. Reads stored data only; not audited.
	ListAccountHealth(ctx context.Context) ([]AccountHealth, error)

	// SetAccountTags is SetPublicKeyTags for an account. Rules for its tags
	// apply from then on, so the account may become dirty.
	SetAccountTags(ctx context.Context, id AccountId, tags []string) error

	// ChangeAccountTags is ChangeKeyTags for accounts.
	ChangeAccountTags(ctx context.Context, ids []AccountId, add []string, remove []string) error

	// AddAccount is CreateAccount and SetAccountTags in one transaction.
	AddAccount(ctx context.Context, d AccountData) (Account, error)

	// EditAccount is UpdateAccount and SetAccountTags in one transaction. A
	// SecretField.Sensitive value left empty keeps the stored one while the
	// connector stays the same, unless d.ClearSecret names it.
	EditAccount(ctx context.Context, id AccountId, d AccountData) (Account, error)

	// UpdateAccount replaces the fields of an account, with the rules of
	// CreateAccount.
	UpdateAccount(ctx context.Context, id AccountId, username string, host string, port int, description string, connectorKey string, connectorSecret map[string]string) (Account, error)

	// SetAccountActive enables or disables an account. Inactive accounts are
	// kept but excluded from ListAccountsDirty, so bulk deploys skip them.
	SetAccountActive(ctx context.Context, id AccountId, active bool) (Account, error)

	// SetAccountsActive is SetAccountActive for several accounts in one
	// transaction, with an audit entry for each.
	SetAccountsActive(ctx context.Context, active bool, ids ...AccountId) error

	// DeleteAccounts deletes the accounts with their tags and the rules
	// naming them, in one transaction.
	DeleteAccounts(ctx context.Context, ids ...AccountId) error

	// IsAccountDirty tells whether the account's host lacks a change, as far as
	// the last deploy or verify knows.
	IsAccountDirty(ctx context.Context, id AccountId) (bool, error)

	// --- Tags & Rules ---

	// ListTags returns every tag a key, account or rule uses or that has
	// metadata, by name.
	ListTags(ctx context.Context) ([]Tag, error)

	// UpdateTag sets the tag's color (see ParseTagColor; empty is the
	// calculated one) and description, audited as tag.update. With both
	// empty the tag has no metadata left.
	UpdateTag(ctx context.Context, name string, color string, description string) error

	// RenameTag renames a tag on keys, accounts, rules and its metadata in
	// one transaction with one audit entry. If newName is in use already the
	// two merge, and newName keeps its metadata where it has some.
	RenameTag(ctx context.Context, oldName string, newName string) error

	// EditTag renames the tag called name to t.Name (see RenameTag) and sets
	// its color and description, in one transaction. A field t leaves as the
	// tag had it keeps what a merge kept.
	EditTag(ctx context.Context, name string, t Tag) error

	// MergeTags renames the tags others to keep, all or none, so their keys,
	// accounts and rules get keep.
	MergeTags(ctx context.Context, others []string, keep string) error

	// DeleteTags takes the tags off all keys and accounts and deletes their
	// metadata and the rules using them, all or none, with one audit entry
	// (tag.delete) for each tag. A rule never gets wider by it.
	DeleteTags(ctx context.Context, names ...string) error

	// CreateRule adds a rule (see Rule; it is normalized first), audited as
	// rule.create. A rule for the same keys and accounts is an error.
	CreateRule(ctx context.Context, rule Rule) (Rule, error)

	// ListRules returns the rules by id, including expired ones when expired.
	ListRules(ctx context.Context, expired bool) ([]Rule, error)

	// UpdateRule sets a rule's expiry; the zero time never expires.
	UpdateRule(ctx context.Context, id RuleId, expiresAt time.Time) (Rule, error)

	// DeleteRule deletes a rule; the keys it gave leave the accounts on their
	// next deploy. It writes a rule.delete audit entry.
	DeleteRule(ctx context.Context, id RuleId) error

	// DeleteRules is DeleteRule for several rules, all or none.
	DeleteRules(ctx context.Context, ids ...RuleId) error

	// ChangeRules is DeleteRules for remove, then CreateRule for each of
	// create, all or none, with an audit entry for each rule.
	ChangeRules(ctx context.Context, create []Rule, remove []RuleId) error

	// --- Deploy & Verify ---

	// DeployAccount writes the account's keys to its host. If Keymaster's
	// login fails afterwards, the old file is restored and the account stays dirty.
	DeployAccount(ctx context.Context, userRequester UserRequester, progress chan<- DeployProgressAccount, accountId AccountId) error

	DeployAccounts(ctx context.Context, userRequester UserRequester, progress chan<- DeployProgressAccounts, accountIds ...AccountId) error

	VerifyAccount(ctx context.Context, userRequester UserRequester, progress chan<- VerifyProgressAccount, accountId AccountId) error

	VerifyAccounts(ctx context.Context, userRequester UserRequester, progress chan<- VerifyProgressAccounts, accountIds ...AccountId) error

	// CompareAccounts is VerifyAccounts that also tells what differs, in the
	// order of accountIds. Nothing on the hosts changes. Accounts that could
	// not be read are left out; progress has their errors.
	CompareAccounts(ctx context.Context, userRequester UserRequester, progress chan<- VerifyProgressAccounts, accountIds ...AccountId) ([]Difference, error)

	// --- Leases ---

	// LeaseRecord reserves a record for an editor: until the lease ends,
	// writes of other callers to it fail with ErrBusy; reading goes on. It
	// ends with ReleaseLease, or LeaseTTL after the last RenewLease. It fails
	// with ErrBusy while another caller has the record. Not audited.
	//
	// Operations on hosts and on the whole database make it read-only while
	// they run: writes and further operations fail with ErrBusy, whoever
	// calls.
	LeaseRecord(ctx context.Context, record Record) (LeaseId, error)

	// RenewLease keeps a lease; it fails with ErrLeaseLost if it has ended.
	RenewLease(ctx context.Context, id LeaseId) error

	// ReleaseLease ends a lease. Unknown ids are ignored.
	ReleaseLease(ctx context.Context, id LeaseId)

	// --- Devices ---
	//
	// They matter to a server that devices elsewhere reach. Each change
	// writes an audit entry.

	// ServerFingerprint identifies the server to devices, as SHA256:...
	ServerFingerprint(ctx context.Context) (string, error)

	// ListDevices returns the paired devices by name, then the removed ones.
	ListDevices(ctx context.Context) ([]Device, error)

	// AddDevice pairs a device by its public key, an authorized_keys line.
	// Names and keys are unique among the devices that are not removed.
	AddDevice(ctx context.Context, name string, publicKey string) (Device, error)

	// LockDevice keeps a device from using the server until UnlockDevice; its
	// sessions end at once, with what they run. Locking it again does nothing.
	// Audits device.lock.
	LockDevice(ctx context.Context, id DeviceId) error

	// UnlockDevice lets a locked device in again and forgets its wrong passwords.
	UnlockDevice(ctx context.Context, id DeviceId) error

	// RemoveDevice keeps a device from using the server; its sessions end at
	// once, with what they run. Removing it again does nothing.
	RemoveDevice(ctx context.Context, id DeviceId) error

	// ListDeviceAuditLogs is ListAuditLogs for what the device did, removed or
	// not. What was done about it, such as removing it, is not among it.
	ListDeviceAuditLogs(ctx context.Context, id DeviceId, after AuditLogId, limit int) ([]AuditLog, error)

	// DeviceActivity counts what the device did since from.
	DeviceActivity(ctx context.Context, id DeviceId, from time.Time) (DeviceActivity, error)

	// PreviewRollback tells what RollbackDevice would do now.
	PreviewRollback(ctx context.Context, id DeviceId, since time.Time) (Rollback, error)

	// RollbackDevice undoes what the device, removed or not, changed since the
	// given second, in one transaction with one audit entry. A value that
	// someone else changed since stays. Nothing happens on hosts. digest is
	// that of the preview: if it would do anything else by now, it does
	// nothing and fails with ErrRollbackChanged.
	RollbackDevice(ctx context.Context, id DeviceId, since time.Time, digest string) (Rollback, error)

	// SetServerPassword sets the password or PIN that devices need for
	// critical calls (see MinServerPassword); an empty one removes it.
	SetServerPassword(ctx context.Context, password string) error

	// --- Other ---

	// ListAuditLogs returns up to limit entries (all for 0), newest first,
	// starting below the entry after (at the newest for 0).
	ListAuditLogs(ctx context.Context, after AuditLogId, limit int) ([]AuditLog, error)

	ListConnectorKeys(ctx context.Context) ([]string, error)

	// ConnectorSecretFields describes the secret a connector expects, with empty
	// values: the blank template for a new account.
	ConnectorSecretFields(ctx context.Context, connectorKey string) ([]SecretField, error)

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
	// fifteen minutes. The caller owns progress and must close it. The port is
	// between 1 and 65535.
	InspectHost(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccount, connectorKey string, host string, port int, username string, credentials *BootstrapCredentials) (HostInspection, error)

	// ProbeOnboarding is ProbeAccount for an open onboarding (needs CanProbe);
	// OnboardAccount uses the result. Audits account.probe.requested and
	// account.probe; the session stays open. The caller closes progress.
	ProbeOnboarding(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccount, id OnboardingId) (OnboardingProbe, error)

	// OnboardAccount finishes an inspected onboarding: it imports the selected
	// keys (indexes into HostInspection.Keys) as public keys, each given to the
	// new account by a rule, generates the account's own key, writes the
	// managed authorized_keys and records its hash. The account gets tags, and
	// the written file includes the keys rules give it; selected keys that
	// other rules already give it for their whole life get no rule. The session
	// is closed afterwards, whether it succeeds or not, unless it was refused
	// for its input or with ErrBusy: then it can be tried again. The caller
	// owns progress and must close it.
	OnboardAccount(ctx context.Context, progress chan<- ProgressAccount, id OnboardingId, description string, tags []string, selectedKeys []int) (Account, error)

	// CancelOnboarding closes an inspected session without changing anything.
	// Unknown ids are ignored.
	CancelOnboarding(ctx context.Context, id OnboardingId)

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
	// account's Serial goes up by one with the new key. The
	// caller owns progress and must close it.
	RotateAccountKey(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccount, id AccountId, keyType string) error

	// RotateAccountKeys is RotateAccountKey for several accounts at once. One
	// that fails keeps its key and does not stop the others; its error is in
	// the progress. Cancelling leaves out those that have not started.
	RotateAccountKeys(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccounts, keyType string, ids ...AccountId) error

	// ProbeAccount tests the target with temporary keys after asking and stores
	// the result (nothing on error). Audits account.probe.requested and
	// account.probe; the caller closes progress.
	ProbeAccount(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccount, id AccountId) ([]HostInfo, error)

	// CreateAccountTransfer installs a temporary access key, writes its private
	// key to w, and deactivates the source account. The key expires on the
	// target after ttl (0 < ttl <= MaxTransferTTL), even if it is never removed.
	// If writing or deactivation fails it attempts to remove the temporary key.
	// The caller must protect the output and close the progress channel.
	CreateAccountTransfer(ctx context.Context, userRequester UserRequester, progress chan<- ProgressAccount, id AccountId, ttl time.Duration, w io.Writer) error

	// ExportData writes a JSON snapshot of all public keys, accounts (including
	// their connector secrets, so protect the output), tags and rules to w;
	// opts add the audit log.
	ExportData(ctx context.Context, w io.Writer, opts ExportOptions) error

	// ImportData restores a snapshot written by ExportData; links and global
	// keys of older snapshots become rules. It wipes all keys, accounts, tags
	// and rules and restores the snapshot with its ids; a snapshot with an
	// audit log replaces the audit log too. It is applied in one transaction
	// and audited.
	ImportData(ctx context.Context, r io.Reader) error

	// MaintainDatabase runs the database engine's housekeeping (e.g. VACUUM).
	MaintainDatabase(ctx context.Context) error
}

// id is a local identifier type used by the API.
type id = int

// PublicKey represents a public key record.
type PublicKeyId id
type PublicKey struct {
	Id          PublicKeyId
	Algorithm   string
	Data        string
	Comment     string
	Description string
	ExpiresAt   time.Time
	// Tags are sorted.
	Tags []string
}

// String is the key's comment, its description if any, and its algorithm.
func (k PublicKey) String() string {
	if k.Description != "" {
		return fmt.Sprintf("%s - %s (%s)", k.Comment, k.Description, k.Algorithm)
	}
	return fmt.Sprintf("%s (%s)", k.Comment, k.Algorithm)
}

// Account represents an account on a target host.
type AccountId id
type Account struct {
	Id       AccountId
	Username string
	Host     string
	Port     int
	// Description is free text saying what the host is, for humans.
	Description string
	// Serial is the version of the account's system key: 1 for its first key,
	// one more with each replacement. Older accounts start at 0.
	Serial    int
	Connector string // ssh, cisco, ...
	// ConnectorSecret is what may be known of the stored secret: Sensitive
	// fields have no value, only IsSet. It is empty when the secret is missing
	// or unreadable; operations that need it then fail with the reason.
	ConnectorSecret []SecretField
	IsActive        bool
	// Tags are sorted.
	Tags []string
	// UnusualServer names non-standard server software ("dropbear_2025.89")
	// seen at the last login; empty otherwise.
	UnusualServer string
}

func (a Account) String() string {
	return fmt.Sprintf("%s %s@%s:%d", a.Connector, a.Username, a.Host, a.Port)
}

// Address is the account as people name it, see [Address].
func (a Account) Address() string { return Address(a.Username, a.Host, a.Port) }

// Address renders user@host, with the port where it is not 22: accounts are
// unique by user, host and port.
func Address(username, host string, port int) string {
	if port == 22 {
		return username + "@" + host
	}
	return username + "@" + net.JoinHostPort(host, strconv.Itoa(port))
}

// Server is one release of server software and the accounts whose targets
// ran it at the last login; see ListServers.
type Server struct {
	// Name is the software, such as "OpenSSH" or "Dropbear"; empty for the
	// accounts whose server is not known.
	Name string
	// Version is the release, such as "10.0p2"; empty if the server did not
	// say.
	Version string
	// Unusual is set if the connector is not mainly built for this software
	// (see Account.UnusualServer).
	Unusual bool
	// Accounts are sorted by id.
	Accounts []AccountId
}

// AccountHealth is what Keymaster knows about an account's host; see
// ListAccountHealth.
type AccountHealth struct {
	Account AccountId
	// Server, Version and Unusual are as in [Server].
	Server  string
	Version string
	Unusual bool
	// SystemKeyType names the type of Keymaster's key ("ed25519"), empty if
	// unknown.
	SystemKeyType string
	// LastContact is the last time Keymaster reached the host, zero if never.
	LastContact time.Time
	// Failures counts failed contacts since LastContact; LastFailure and
	// FailureCategory (an errcat category) describe the latest one.
	Failures        int
	LastFailure     time.Time
	FailureCategory string
	// Findings are ordered as FindingCodes.
	Findings []Finding
}

// Codes of the findings the client adds to the connector's ones.
const (
	// FindingFailing: the last FailingAfter contacts or more failed.
	FindingFailing = "failing"
	// FindingStale: no contact for StaleAfter.
	FindingStale = "stale"
	// FindingNeverReached: Keymaster never reached the host.
	FindingNeverReached = "never_reached"
	// FindingRotationPending: a key rotation did not finish; the old key may
	// still work on the host.
	FindingRotationPending = "rotation_pending"
	// FindingKeysNotRead, FindingOtherKeys and FindingPossibleKeys are the
	// connector's findings about keys outside of the managed file.
	FindingKeysNotRead  = connector.FindingKeysNotRead
	FindingOtherKeys    = connector.FindingOtherKeys
	FindingPossibleKeys = connector.FindingPossibleKeys
)

// FailingAfter is how many failed contacts in a row make an account failing.
const FailingAfter = 3

// StaleAfter is how long without contact makes an account stale.
const StaleAfter = 30 * 24 * time.Hour

// SeriousFindings is how many of FindingCodes need action soon.
const SeriousFindings = 4

// FindingCodes lists every finding code, most serious first.
var FindingCodes = []string{
	FindingFailing,
	connector.FindingNothingWorks,
	connector.FindingKeysNotRead,
	FindingRotationPending,
	FindingStale,
	FindingNeverReached,
	connector.FindingOtherKeys,
	connector.FindingPossibleKeys,
	connector.FindingForeignLogin,
	connector.FindingWeakKeyLine,
	connector.FindingUntested,
	connector.FindingUnusualServer,
}

// Findings returns the findings of an active account: the connector's plus
// the client's for its contacts and rotation, ordered as FindingCodes.
// Inactive accounts are not contacted, so they have none.
func Findings(h AccountHealth, active, rotationPending bool, connectorFindings []Finding, now time.Time) []Finding {
	if !active {
		return nil
	}
	found := slices.Clone(connectorFindings)
	add := func(code, detail string) { found = append(found, Finding{code, detail}) }
	switch {
	case h.Failures >= FailingAfter:
		add(FindingFailing, h.FailureCategory)
	case h.LastContact.IsZero():
		add(FindingNeverReached, "")
	}
	if !h.LastContact.IsZero() && now.Sub(h.LastContact) >= StaleAfter {
		add(FindingStale, h.LastContact.UTC().Format(time.DateOnly))
	}
	if rotationPending {
		add(FindingRotationPending, "")
	}
	rank := func(f Finding) int {
		if i := slices.Index(FindingCodes, f.Code); i >= 0 {
			return i
		}
		return len(FindingCodes)
	}
	slices.SortStableFunc(found, func(a, b Finding) int { return rank(a) - rank(b) })
	return found
}

type AuditLogId id

// ExportOptions chooses what ExportData writes besides keys, accounts, tags
// and rules.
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
	// Changes are the values the entry changed, as long as they are kept.
	Changes []AuditChange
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
	SecretChoice                = connector.SecretChoice
	HostInfo                    = connector.HostInfo
	Finding                     = connector.Finding
	BootstrapCredentials        = connector.BootstrapCredentials
)

type ProgressAccountWithError struct {
	ProgressAccount
	Err error
}

// ProgressAccounts is the progress of every account of an operation. A value
// sent on a progress channel belongs to the receiver, which may keep it: the
// sender sends a [ProgressAccounts.Clone] and never changes it afterwards.
type ProgressAccounts struct {
	Accounts map[AccountId]*ProgressAccountWithError
}

// Clone is a copy that shares nothing with dp.
func (dp ProgressAccounts) Clone() ProgressAccounts {
	accounts := make(map[AccountId]*ProgressAccountWithError, len(dp.Accounts))
	for id, p := range dp.Accounts {
		if p == nil {
			accounts[id] = nil
			continue
		}
		c := *p
		accounts[id] = &c
	}
	return ProgressAccounts{accounts}
}

func (dp ProgressAccounts) Progress() float64 {
	var total float64
	for _, dap := range dp.Accounts {
		total += dap.Progress
	}

	return total / float64(len(dp.Accounts))
}

// Failed are the accounts that ended with an error, sorted; one stopped by
// a cancel did not fail.
func (dp ProgressAccounts) Failed() []AccountId {
	var ids []AccountId
	for id, p := range dp.Accounts {
		if p != nil && p.Err != nil && !errors.Is(p.Err, context.Canceled) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// Errors counts the accounts that ended with an error, a cancel included.
func (dp ProgressAccounts) Errors() int {
	n := 0
	for _, p := range dp.Accounts {
		if p != nil && p.Err != nil {
			n++
		}
	}
	return n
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
	// CanProbe tells whether ProbeOnboarding can test the host first.
	CanProbe bool
	// Doubtful indexes Keys a UI should not keep by default.
	Doubtful []int
	// NewKey describes the key OnboardAccount would write.
	NewKey []HostInfo
}

// KeptByDefault tells for each key found whether it stays unless the user
// drops it: all but the doubtful ones.
func (in HostInspection) KeptByDefault() []bool {
	kept := make([]bool, len(in.Keys))
	for i := range kept {
		kept[i] = !slices.Contains(in.Doubtful, i)
	}
	return kept
}

// OnboardingProbe is what ProbeOnboarding found.
type OnboardingProbe struct {
	Found []HostInfo
	// NewKey replaces HostInspection.NewKey.
	NewKey []HostInfo
}

// DecommisionTargetProgress reports progress for target decommissioning.
type DecommisionTargetProgress struct {
	Percent float64
	// ...
}
