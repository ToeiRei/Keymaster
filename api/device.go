// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package api

import (
	"context"
	"crypto/ed25519"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

// MaxUnlockAttempts is how many wrong passwords in a row lock a device.
const MaxUnlockAttempts = 10

// MinServerPassword is how many characters a password or PIN needs. It can be
// short, as only the server can try it, and stops after MaxUnlockAttempts.
const MinServerPassword = 6

var (
	// ErrDeviceUnknown refuses a key that is not paired with the server.
	ErrDeviceUnknown error = i18n.NewError("errors.client.device_unknown")
	// ErrDeviceLocked refuses a device after too many wrong passwords.
	ErrDeviceLocked error = i18n.NewError("errors.client.device_locked")
	// ErrPasswordNeeded refuses a critical call until the session gave the
	// server's password.
	ErrPasswordNeeded error = i18n.NewError("errors.client.password_needed")
	// ErrPasswordWrong refuses a password.
	ErrPasswordWrong error = i18n.NewError("errors.client.password_wrong")
	// ErrNoPassword refuses critical calls of other devices while the server
	// has no password.
	ErrNoPassword error = i18n.NewError("errors.client.no_password")
	// ErrLoginNeeded refuses sessions without a login.
	ErrLoginNeeded error = i18n.NewError("errors.client.login_needed")
	// ErrLoginInvalid refuses a login that does not prove its key, or comes
	// too late.
	ErrLoginInvalid error = i18n.NewError("errors.client.login_invalid")
)

// DeviceId identifies a paired device; it is never used again.
type DeviceId id

// Device is a device that may use the server from elsewhere; it proves who
// it is with its SSH key.
type Device struct {
	Id   DeviceId
	Name string
	// PublicKey is an authorized_keys line without comment.
	PublicKey   string
	Fingerprint string
	Added       time.Time
	// LastSeen and LastAddress are of its last login, as the server saw them;
	// zero if there was none.
	LastSeen    time.Time
	LastAddress string
	// Locked devices gave too many wrong passwords, see UnlockDevice.
	Locked bool
	// Removed devices can no longer log in; they stay for the audit log.
	Removed bool
}

// AuditChange is a value that an audit entry changed. A new record has all
// its values in After, a deleted one in Before.
type AuditChange struct {
	Record Record
	// Field is named as in AuditLogDetails.
	Field         string
	Before, After string
	// Secret values are left out; they differ.
	Secret bool
}

// Rollback is what undoing the changes of a device does; see RollbackDevice.
type Rollback struct {
	// Undone are the values taken back: After is what they are again.
	Undone []AuditChange
	// Kept were changed again by someone else, or something new depends on
	// them; After is what stays.
	Kept []AuditChange
	// OnHosts are entries whose effect is outside the database: changed hosts,
	// restored backups. It is for a human to decide about them.
	OnHosts []AuditLog
	// Accounts are those that need a deploy afterwards.
	Accounts []AccountId
}

// Gate is what a server asks the core about devices that want in. It is not
// part of [Service], as no frontend needs it.
type Gate interface {
	// ServerKey is the identity of the server, made when first needed.
	ServerKey(ctx context.Context) (ed25519.PrivateKey, error)
	// FindDevice returns the paired device with the key, in SSH wire format;
	// ErrDeviceUnknown if there is none, ErrDeviceLocked if it is locked.
	FindDevice(ctx context.Context, publicKey []byte) (Device, error)
	// DeviceSeen records a login. Not audited.
	DeviceSeen(ctx context.Context, id DeviceId, address string) error
	// CheckServerPassword fails with ErrPasswordWrong, ErrNoPassword, or
	// ErrDeviceLocked once the device failed MaxUnlockAttempts times in a row.
	// It audits device.unlock or device.unlock_failed.
	CheckServerPassword(ctx context.Context, id DeviceId, password string) error
	// HasServerPassword tells whether one is set.
	HasServerPassword(ctx context.Context) (bool, error)
	// CheckAdminPassword is CheckServerPassword for a login to the admin UI,
	// where no device can be locked: whoever calls it slows down attempts. It
	// audits server.login or server.login_failed.
	CheckAdminPassword(ctx context.Context, password string) error
	// AdminLoggedIn audits server.login for a login with a link.
	AdminLoggedIn(ctx context.Context) error
}
