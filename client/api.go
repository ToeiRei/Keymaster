// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package client is all a frontend needs to know: the [Client] interface with
// its records, which are those of package api, and helpers for frontends.
package client

import (
	"time"

	"github.com/toeirei/keymaster/v2/api"
)

// Client is what a frontend talks to, see [api.Service].
type Client = api.Service

// The records and rules of the contract, see package api.
type (
	Access                      = api.Access
	AccessData                  = api.AccessData
	AccessSource                = api.AccessSource
	Account                     = api.Account
	AccountData                 = api.AccountData
	AccountHealth               = api.AccountHealth
	AccountId                   = api.AccountId
	AdminLink                   = api.AdminLink
	AuditChange                 = api.AuditChange
	AuditLog                    = api.AuditLog
	AuditLogDetail              = api.AuditLogDetail
	AuditLogDetails             = api.AuditLogDetails
	AuditLogId                  = api.AuditLogId
	AuditLogMetadata            = api.AuditLogMetadata
	BootstrapCredentials        = api.BootstrapCredentials
	BootstrapKey                = api.BootstrapKey
	Change                      = api.Change
	ChangeReason                = api.ChangeReason
	CompareData                 = api.CompareData
	Comparison                  = api.Comparison
	DecommissionProgressAccount = api.DecommissionProgressAccount
	DeployProgressAccount       = api.DeployProgressAccount
	DeployProgressAccounts      = api.DeployProgressAccounts
	Device                      = api.Device
	DeviceId                    = api.DeviceId
	DeviceActivity              = api.DeviceActivity
	ActivityCount               = api.ActivityCount
	Difference                  = api.Difference
	ExportOptions               = api.ExportOptions
	Finding                     = api.Finding
	HostInfo                    = api.HostInfo
	HostInspection              = api.HostInspection
	HostKey                     = api.HostKey
	KeyDifference               = api.KeyDifference
	LeaseId                     = api.LeaseId
	LineDifference              = api.LineDifference
	NewPublicKey                = api.NewPublicKey
	NoLeases                    = api.NoLeases
	OnboardingId                = api.OnboardingId
	OnboardingProbe             = api.OnboardingProbe
	ProgressAccount             = api.ProgressAccount
	ProgressAccountWithError    = api.ProgressAccountWithError
	ProgressAccounts            = api.ProgressAccounts
	PublicKey                   = api.PublicKey
	PublicKeyId                 = api.PublicKeyId
	Record                      = api.Record
	RecordKind                  = api.RecordKind
	Rollback                    = api.Rollback
	Rule                        = api.Rule
	RuleId                      = api.RuleId
	SecretChoice                = api.SecretChoice
	SecretField                 = api.SecretField
	Server                      = api.Server
	Tag                         = api.Tag
	UserRequester               = api.UserRequester
	VerifyProgressAccount       = api.VerifyProgressAccount
	VerifyProgressAccounts      = api.VerifyProgressAccounts
)

// The limits and codes of the contract, see package api.
const (
	DefaultTransferTTL     = api.DefaultTransferTTL
	MaxTransferTTL         = api.MaxTransferTTL
	FailingAfter           = api.FailingAfter
	StaleAfter             = api.StaleAfter
	SeriousFindings        = api.SeriousFindings
	FindingFailing         = api.FindingFailing
	FindingStale           = api.FindingStale
	FindingNeverReached    = api.FindingNeverReached
	FindingRotationPending = api.FindingRotationPending
	FindingKeysNotRead     = api.FindingKeysNotRead
	FindingOtherKeys       = api.FindingOtherKeys
	FindingPossibleKeys    = api.FindingPossibleKeys
	MaxTagLength           = api.MaxTagLength
	TagColorAuto           = api.TagColorAuto
	LeaseTTL               = api.LeaseTTL
	PublicKeyRecord        = api.PublicKeyRecord
	AccountRecord          = api.AccountRecord
	TagRecord              = api.TagRecord
	RuleRecord             = api.RuleRecord
	DeviceRecord           = api.DeviceRecord
	MinServerPassword      = api.MinServerPassword
	MaxUnlockAttempts      = api.MaxUnlockAttempts
)

// The errors a frontend can tell apart, see package api.
var (
	ErrBusy      = api.ErrBusy
	ErrLeaseLost = api.ErrLeaseLost
	ErrLocked    = api.ErrLocked
	ErrLockLost  = api.ErrLockLost

	ErrDeviceUnknown   = api.ErrDeviceUnknown
	ErrDeviceLocked    = api.ErrDeviceLocked
	ErrPasswordNeeded  = api.ErrPasswordNeeded
	ErrPasswordWrong   = api.ErrPasswordWrong
	ErrNoPassword      = api.ErrNoPassword
	ErrServerOnly      = api.ErrServerOnly
	ErrRollbackChanged = api.ErrRollbackChanged
)

// What a deploy changes, and why, see [Difference].
const (
	Unchanged = api.Unchanged
	Added     = api.Added
	Removed   = api.Removed
	Changed   = api.Changed

	ReasonNone    = api.ReasonNone
	ReasonRule    = api.ReasonRule
	ReasonNoRule  = api.ReasonNoRule
	ReasonExpired = api.ReasonExpired
	ReasonUnknown = api.ReasonUnknown
	ReasonExpiry  = api.ReasonExpiry
	ReasonText    = api.ReasonText
	ReasonSystem  = api.ReasonSystem
	ReasonMarked  = api.ReasonMarked
)

// FindingCodes lists every finding code, most serious first.
var FindingCodes = api.FindingCodes

// TagColors are the color names a tag can have, see [api.TagColors].
var TagColors = api.TagColors

// Address is [api.Address].
func Address(username, host string, port int) string {
	return api.Address(username, host, port)
}

// Compare is [api.Compare].
func Compare(account AccountId, c Comparison, data CompareData) Difference {
	return api.Compare(account, c, data)
}

// OutOfSync is [api.OutOfSync].
func OutOfSync(err error) bool {
	return api.OutOfSync(err)
}

// Expired is [api.Expired].
func Expired(expiresAt, now time.Time) bool {
	return api.Expired(expiresAt, now)
}

// Findings is [api.Findings].
func Findings(h AccountHealth, active, rotationPending bool, connectorFindings []Finding, now time.Time) []Finding {
	return api.Findings(h, active, rotationPending, connectorFindings, now)
}

// HasTags is [api.HasTags].
func HasTags(have, want []string) bool {
	return api.HasTags(have, want)
}

// KeepSecret is [api.KeepSecret].
func KeepSecret(fields []SecretField, stored, edited map[string]string) map[string]string {
	return api.KeepSecret(fields, stored, edited)
}

// NormalizeTag is [api.NormalizeTag].
func NormalizeTag(tag string) (string, error) {
	return api.NormalizeTag(tag)
}

// NormalizeTagDescription is [api.NormalizeTagDescription].
func NormalizeTagDescription(description string) (string, error) {
	return api.NormalizeTagDescription(description)
}

// NormalizeTags is [api.NormalizeTags].
func NormalizeTags(tags []string) ([]string, error) {
	return api.NormalizeTags(tags)
}

// ParseTagColor is [api.ParseTagColor].
func ParseTagColor(color string) (string, error) {
	return api.ParseTagColor(color)
}

// ResolveAccess is [api.ResolveAccess].
func ResolveAccess(data AccessData, accounts []Account, now time.Time, expired bool) map[AccountId][]Access {
	return api.ResolveAccess(data, accounts, now, expired)
}

// SecretValues is [api.SecretValues].
func SecretValues(fields []SecretField) map[string]string {
	return api.SecretValues(fields)
}

// SimilarTags is [api.SimilarTags].
func SimilarTags(name string, names []string) []string {
	return api.SimilarTags(name, names)
}

// TagColor is [api.TagColor].
func TagColor(name, color string) string {
	return api.TagColor(name, color)
}

// TagColorText is [api.TagColorText].
func TagColorText(name, color string) string {
	return api.TagColorText(name, color)
}
