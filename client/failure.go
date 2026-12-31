// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file sorts errors from reaching a host into a few kinds that a
// frontend can explain in plain words.

package client

import (
	"errors"
	"strings"

	"github.com/toeirei/keymaster/v2/i18n"
)

// Failure is why a host could not be reached, in kinds a frontend can put
// into plain words; the error's own text stays there for the details.
type Failure string

// The kinds of failures.
const (
	// FailureOther is everything without a kind of its own.
	FailureOther Failure = "other"
	// FailureName is a host name nobody knows.
	FailureName Failure = "name"
	// FailureTimeout is a host that does not answer, FailureRoute one there
	// is no way to, FailureRefused one that takes no connection.
	FailureTimeout Failure = "timeout"
	FailureRoute   Failure = "route"
	FailureRefused Failure = "refused"
	// FailureLogin is a host that does not let Keymaster in, FailureHostKey
	// one that is not trusted or not the one it was.
	FailureLogin   Failure = "login"
	FailureHostKey Failure = "hostkey"
)

// failureTexts are what the errors of the network and of SSH contain; they
// are not translated. The first match counts, so a name that could not be
// looked up in time is a name.
var failureTexts = []struct {
	failure Failure
	texts   []string
}{
	{FailureName, []string{"no such host", "lookup "}},
	{FailureLogin, []string{"unable to authenticate"}},
	{FailureRoute, []string{"no route to host", "network is unreachable", "host is down"}},
	{FailureRefused, []string{"connection refused"}},
	{FailureTimeout, []string{"i/o timeout", "timed out", "deadline exceeded"}},
	// last: a host key that could not be read says why in the same breath
	{FailureHostKey, []string{"knownhosts:", "host key"}},
}

// failureIDs are the messages of the connectors that name their reason.
var failureIDs = map[string]Failure{
	"errors.ssh.hostkey_verification_failed": FailureHostKey,
	"errors.ssh.unknown_hostkey":             FailureHostKey,
	"errors.ssh.hostkey_mismatch":            FailureHostKey,
	"errors.ssh.hostkey_mismatch_expected":   FailureHostKey,
	"errors.connector.hostkey_unknown":       FailureHostKey,
	"errors.connector.hostkey_mismatch":      FailureHostKey,
	"errors.ssh.auth_failed":                 FailureLogin,
	"errors.ssh.no_auth_method":              FailureLogin,
	"errors.ssh.connect_refused":             FailureRefused,
	"errors.ssh.connect_timeout":             FailureTimeout,
}

// FailureOf tells why err happened.
func FailureOf(err error) Failure {
	if err == nil {
		return FailureOther
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, failureTexts[0].texts[0]) {
		return FailureName
	}
	otherwise := FailureOther
	for e := err; e != nil; e = errors.Unwrap(e) {
		if l, ok := e.(*i18n.LocalizedError); ok {
			if l.MessageID() == "errors.connector.hostkey_probe" {
				// what it wraps may know better
				otherwise = FailureHostKey
			}
			if f, ok := failureIDs[l.MessageID()]; ok {
				return f
			}
		}
	}
	for _, f := range failureTexts {
		for _, t := range f.texts {
			if strings.Contains(text, t) {
				return f.failure
			}
		}
	}
	return otherwise
}
