// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
)

// LeaseTTL is how long a lease outlives its last renewal, so the lease of a
// frontend that vanished ends by itself.
const LeaseTTL = 60 * time.Second

var (
	// ErrBusy is in the chain of every error about a record someone else is
	// editing, or about a running operation that keeps the database read-only.
	ErrBusy error = i18n.NewError("errors.client.busy")
	// ErrLeaseLost reports a lease that ended before it was released.
	ErrLeaseLost error = i18n.NewError("errors.client.lease_lost")
	// ErrLocked reports that another Keymaster holds the database.
	ErrLocked = errors.New("database is in use by another Keymaster instance")
	// ErrLockLost reports that this Keymaster no longer holds the database.
	// Every call fails from then on.
	ErrLockLost = errors.New("database lock lost")
	// ErrTransferRefused is what the writer of CreateAccountTransfer answers
	// when the user does not take the key, which is then removed again.
	ErrTransferRefused = errors.New("transfer key not taken")
)

// RecordKind is what a [Record] is.
type RecordKind int

// The kinds of records an editor can lease.
const (
	PublicKeyRecord RecordKind = iota + 1
	AccountRecord
	TagRecord
	RuleRecord
	DeviceRecord
)

// Record names a record: tags by Name, all others by Id.
type Record struct {
	Kind RecordKind
	Id   int
	Name string
}

// Label is the record for humans, such as "Account 3".
func (r Record) Label() fmt.Stringer {
	entity := map[RecordKind]string{
		PublicKeyRecord: "public_key.entity_singular",
		AccountRecord:   "account.entity_singular",
		TagRecord:       "tags.entity_singular",
		RuleRecord:      "rules.entity_singular",
		DeviceRecord:    "device.entity_singular",
	}[r.Kind]
	return i18n.Join(" ", i18n.Text(entity), i18n.RawText(cmp.Or(r.Name, strconv.Itoa(r.Id))))
}

// LeaseId identifies a lease of the caller that got it.
type LeaseId id

type sessionKey struct{}

// WithSession returns ctx for calls of the frontend session; leases belong to
// it. Calls without one belong to this process.
func WithSession(ctx context.Context, session string) context.Context {
	return context.WithValue(ctx, sessionKey{}, session)
}

// SessionOf returns the session of ctx, "" for this process.
func SessionOf(ctx context.Context) string {
	session, _ := ctx.Value(sessionKey{}).(string)
	return session
}

// SessionEnder is implemented by a [Service] that keeps something for each
// session; a server tells it when a frontend is gone.
type SessionEnder interface {
	EndSession(session string)
}

// NoLeases gives leases to everyone; embed it where there is one caller only.
type NoLeases struct{}

// LeaseRecord implements [Service].
func (NoLeases) LeaseRecord(context.Context, Record) (LeaseId, error) { return 0, nil }

// RenewLease implements [Service].
func (NoLeases) RenewLease(context.Context, LeaseId) error { return nil }

// ReleaseLease implements [Service].
func (NoLeases) ReleaseLease(context.Context, LeaseId) {}
