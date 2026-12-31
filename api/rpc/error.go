// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package rpc

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"sync"

	"github.com/toeirei/keymaster/v2/api"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/i18n"
)

// SessionHeader names the session of a call.
const SessionHeader = "Keymaster-Session"

// Codes of errors that are a kind rather than one value.
const (
	codeNetwork        = "network"
	codeNetworkTimeout = "network_timeout"
)

// ErrSessionUnknown refuses calls of a session that has ended; nothing was
// done for them.
var ErrSessionUnknown error = i18n.NewError("errors.client.session_unknown")

type knownError struct {
	code string
	err  error
}

// known are the errors errors.Is finds on both sides, most specific first.
var (
	knownMu sync.RWMutex
	known   = []knownError{
		{"canceled", context.Canceled},
		{"deadline_exceeded", context.DeadlineExceeded},
		{"busy", api.ErrBusy},
		{"lease_lost", api.ErrLeaseLost},
		{"locked", api.ErrLocked},
		{"lock_lost", api.ErrLockLost},
		{"transfer_refused", api.ErrTransferRefused},
		{"session_unknown", ErrSessionUnknown},
		{"device_unknown", api.ErrDeviceUnknown},
		{"device_locked", api.ErrDeviceLocked},
		{"password_needed", api.ErrPasswordNeeded},
		{"password_wrong", api.ErrPasswordWrong},
		{"no_password", api.ErrNoPassword},
		{"server_only", api.ErrServerOnly},
		{"login_needed", api.ErrLoginNeeded},
		{"login_invalid", api.ErrLoginInvalid},
		{"rollback_changed", api.ErrRollbackChanged},
		{"admin_off", api.ErrAdminOff},
		{"admin_login", api.ErrAdminLogin},
		{"admin_link", api.ErrAdminLink},
		{"admin_pin", api.ErrAdminPIN},
		{"admin_paused", api.ErrAdminPaused},
		// the categories of package errcat
		{"permission_denied", fs.ErrPermission},
		{"not_found", fs.ErrNotExist},
		{"already_exists", fs.ErrExist},
	}
)

// RegisterError makes err known by code to both sides, if both register it.
func RegisterError(code string, err error) {
	knownMu.Lock()
	defer knownMu.Unlock()
	known = append(known, knownError{code, err})
}

// codeOf is the code of err itself, not of what it wraps.
func codeOf(err error) string {
	knownMu.RLock()
	defer knownMu.RUnlock()
	is, _ := err.(interface{ Is(error) bool })
	for _, k := range known {
		if sameError(err, k.err) || is != nil && is.Is(k.err) {
			return k.code
		}
	}
	if n, ok := err.(net.Error); ok {
		if n.Timeout() {
			return codeNetworkTimeout
		}
		return codeNetwork
	}
	return ""
}

func byCode(code string) error {
	knownMu.RLock()
	defer knownMu.RUnlock()
	for _, k := range known {
		if k.code == code {
			return k.err
		}
	}
	return nil
}

// sameError compares identities; some error types cannot be compared.
func sameError(a, b error) (same bool) {
	defer func() { _ = recover() }()
	return a == b
}

// returned is an error of the other side on its way back.
type returned struct {
	error
	origin uint32
}

func (e returned) Unwrap() error { return e.error }

// Returned marks err as the one the other side sent with the number origin,
// so it gets back its own instead of a copy.
func Returned(err error, origin uint32) error { return returned{err, origin} }

// FromError converts err with everything it wraps, nil for nil.
func FromError(err error) *pb.Error {
	if err == nil {
		return nil
	}
	if r, ok := err.(returned); ok {
		e := FromError(r.error)
		e.Origin = r.origin
		return e
	}
	e := &pb.Error{Text: valid(err.Error()), Code: codeOf(err)}
	if m, ok := err.(i18n.Localized); ok {
		e.Message = fromMessage(m)
		e.WrapsLast = errors.Unwrap(err) != nil
		return e
	}
	switch u := err.(type) {
	case interface{ Unwrap() error }:
		if wrapped := u.Unwrap(); wrapped != nil {
			e.Wraps = []*pb.Error{FromError(wrapped)}
		}
	case interface{ Unwrap() []error }:
		for _, wrapped := range u.Unwrap() {
			e.Wraps = append(e.Wraps, FromError(wrapped))
		}
	}
	return e
}

// ToError converts an error back. errors.Is finds the known errors in it, and
// messages this side has are in its language.
func ToError(e *pb.Error) error { return ToErrorFrom(e, nil) }

// ToErrorFrom is [ToError] for an error that may hold those this side sent,
// see [Returned]; own finds them by number.
func ToErrorFrom(e *pb.Error, own func(origin uint32) error) error {
	if e == nil {
		return nil
	}
	if e.GetOrigin() != 0 && own != nil {
		if err := own(e.GetOrigin()); err != nil {
			return err
		}
	}
	is := byCode(e.GetCode())
	id := e.GetMessage().GetId()
	if m, ok := is.(i18n.Localized); is != nil && (ok && m.MessageID() == id || !ok && is.Error() == e.GetText()) {
		return is
	}
	if id != "" && i18n.T(id) != id {
		args := toArgs(e.GetMessage())
		last := len(args) - 1
		if !e.GetWrapsLast() || last < 0 {
			return i18n.NewError(id, args...)
		}
		if wrapped := ToErrorFrom(e.GetMessage().GetArgs()[last].GetError(), own); wrapped != nil {
			return i18n.WrapError(wrapped, id, args[:last]...)
		}
		return i18n.NewError(id, args...)
	}
	far := &farError{e.GetText(), is, nil}
	for _, wrapped := range e.GetWraps() {
		far.wraps = append(far.wraps, ToErrorFrom(wrapped, own))
	}
	if e.GetWrapsLast() {
		if args := e.GetMessage().GetArgs(); len(args) > 0 {
			if wrapped := ToErrorFrom(args[len(args)-1].GetError(), own); wrapped != nil {
				far.wraps = append(far.wraps, wrapped)
			}
		}
	}
	switch e.GetCode() {
	case codeNetwork:
		return &farNetworkError{far, false}
	case codeNetworkTimeout:
		return &farNetworkError{far, true}
	}
	return far
}

// farError is an error of the other side that has no message here.
type farError struct {
	text  string
	is    error
	wraps []error
}

func (e *farError) Error() string        { return e.text }
func (e *farError) Unwrap() []error      { return e.wraps }
func (e *farError) Is(target error) bool { return e.is != nil && sameError(target, e.is) }

type farNetworkError struct {
	*farError
	timeout bool
}

// *[farNetworkError] implements [net.Error]
var _ net.Error = (*farNetworkError)(nil)

func (e *farNetworkError) Timeout() bool   { return e.timeout }
func (e *farNetworkError) Temporary() bool { return false }
