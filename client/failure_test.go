// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that errors from reaching a host are sorted into the right
// kind of failure.

package client

import (
	"errors"
	"testing"

	"github.com/toeirei/keymaster/v2/i18n"
)

func TestFailureOf(t *testing.T) {
	wrap := func(id string, inner string) error {
		return i18n.WrapError(i18n.WrapError(errors.New(inner), id, "h", "h"), "errors.connector.connect", "u", "h")
	}
	for _, c := range []struct {
		err  error
		want Failure
	}{
		{nil, FailureOther},
		{errors.New("disk full"), FailureOther},
		{wrap("errors.ssh.connect_failed", "dial tcp: lookup web-01: no such host"), FailureName},
		{wrap("errors.ssh.connect_timeout", "dial tcp: lookup web-01: i/o timeout"), FailureTimeout},
		{wrap("errors.ssh.connect_failed", "dial tcp 10.0.0.1:22: connect: no route to host"), FailureRoute},
		{wrap("errors.ssh.connect_refused", "connection refused"), FailureRefused},
		{wrap("errors.ssh.auth_failed", "ssh: unable to authenticate"), FailureLogin},
		{wrap("errors.ssh.connect_failed", "knownhosts: key mismatch"), FailureHostKey},
		{errors.New("failed to read the host key of web-01:22: dial tcp: lookup web-01: no such host"), FailureName},
		{errors.New("failed to read the host key of web-01:22: dial tcp: i/o timeout"), FailureTimeout},
		{errors.New("failed to read the host key of web-01:22: connect: connection refused"), FailureRefused},
		{errors.New("the host key has changed"), FailureHostKey},
		{errors.New("ssh: handshake failed: ssh: unable to authenticate"), FailureLogin},
		// a file that must not be written is no login that failed
		{wrap("errors.connector.deploy_keys", "permission denied"), FailureOther},
	} {
		if got := FailureOf(c.err); got != c.want {
			t.Errorf("%v: %s, want %s", c.err, got, c.want)
		}
	}
}

// The reason is told by the kind of the message, as its text is translated.
func TestFailureOfAHostKeyInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { i18n.SetLang("en") })
	for _, lang := range []string{"en", "de"} {
		i18n.SetLang(lang)
		for id, args := range map[string][]any{
			"errors.connector.hostkey_unknown":  {"h", "SHA256:x"},
			"errors.connector.hostkey_mismatch": {"h", "SHA256:x"},
		} {
			if got := FailureOf(i18n.NewError(id, args...)); got != FailureHostKey {
				t.Errorf("%s, %s: %s", lang, id, got)
			}
		}
		for inner, want := range map[string]Failure{"i/o timeout": FailureTimeout, "it broke": FailureHostKey} {
			if got := FailureOf(i18n.WrapError(errors.New(inner), "errors.connector.hostkey_probe", "h")); got != want {
				t.Errorf("%s, probe with %q: %s", lang, inner, got)
			}
		}
	}
}
