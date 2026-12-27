// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package api

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/toeirei/keymaster/v2/i18n"
)

// MinAdminPassword is how many characters the server's password needs before
// it opens the admin UI, too: there, nobody has to have a paired device.
const MinAdminPassword = 10

var (
	// ErrAdminOff reports a server without an admin UI.
	ErrAdminOff error = i18n.NewError("errors.client.admin_off")
	// ErrAdminLogin refuses calls of a browser that is not logged in.
	ErrAdminLogin error = i18n.NewError("errors.client.admin_login")
	// ErrAdminLink refuses a login link that was used or is too old.
	ErrAdminLink error = i18n.NewError("errors.client.admin_link")
	// ErrAdminPIN refuses a PIN or a short password for the admin UI.
	ErrAdminPIN error = i18n.NewError("errors.client.admin_pin", MinAdminPassword)
	// ErrAdminPaused refuses passwords after too many wrong ones, until
	// someone logs in with a link.
	ErrAdminPaused error = i18n.NewError("errors.client.admin_paused")
)

// CheckAdminPassword fails with ErrAdminPIN if the password is too weak for
// the admin UI, right or not.
func CheckAdminPassword(password string) error {
	if utf8.RuneCountInString(password) < MinAdminPassword || strings.Trim(password, "0123456789") == "" {
		return ErrAdminPIN
	}
	return nil
}

// AdminLink lets a browser in once.
type AdminLink struct {
	// URL is the address of the admin UI. Its host is empty if the server
	// listens on all of its addresses.
	URL string
	// Code is a secret.
	Code    string
	Expires time.Time
}

// BackupInfo tells what is in a backup.
type BackupInfo struct {
	Created                           time.Time
	PublicKeys, Accounts, Rules, Tags int
	// Audit tells that restoring it replaces the audit log, too.
	Audit        bool
	AuditEntries int
}

// Lock is something that keeps others from changing the database: a lease on
// a record, or a running operation.
type Lock struct {
	// Lease is 0 for an operation.
	Lease  LeaseId
	Record Record
	// Operation is the message id of its name, "" for a lease.
	Operation string
	Holder    string
	// Session is a secret of the holder, see [WithSession].
	Session string
	// Expires is when a lease ends unless it is renewed.
	Expires time.Time
}

// LockKeeper is implemented by a [Service] that can tell about its locks.
type LockKeeper interface {
	// Locks lists the running operation and then the leases, oldest first.
	Locks() []Lock
	// BreakLease ends a lease of anyone; its holder can no longer renew it.
	BreakLease(id LeaseId)
	// Operate makes the database read-only for the operation called name, an
	// i18n id, until done.
	Operate(ctx context.Context, name string) (done func(), err error)
}

// DatabaseInfo is about the database a server uses.
type DatabaseInfo struct {
	Type string
	// Place is where it is, without credentials.
	Place string
	// Size is in bytes.
	Size int64
	// Migration is the version of its schema.
	Migration string
	// Response is how long a simple query took.
	Response time.Duration
	// Maintained is when it was cleaned up last, zero for never.
	Maintained time.Time
}

// DatabaseCheck is what a test of another database found.
type DatabaseCheck struct {
	Place string
	// Unused tells that it is empty, so everything can move there.
	Unused bool
}
