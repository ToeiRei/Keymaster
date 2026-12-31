// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// The choices offered when a target's host key is not the one the cache pinned,
// in the order they are presented to the user.
const (
	hostKeyAllowOnce = iota
	hostKeyTrust
)

// hostKeyProbe is the seam the host-key handshake goes through, so tests can
// hand [resolveKnownHost] a key without a network.
var hostKeyProbe = probeHostKey

// errHostKeyCaptured is how the probe's callback rejects the key it captured.
var errHostKeyCaptured = errors.New("host key captured")

// probeHostKey opens a throwaway handshake to read the host key a target
// presents. Its callback rejects every key, so the handshake fails right after
// the key exchange; by then the callback has captured the key, which is all
// this needs.
func probeHostKey(ctx context.Context, addr string, timeout time.Duration) (ssh.PublicKey, error) {
	conn, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, i18n.WrapError(err, "errors.connector.hostkey_probe", addr)
	}
	defer conn.Close() //nolint:errcheck // throwaway probe connection
	_ = conn.SetDeadline(time.Now().Add(timeout))
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	var presented ssh.PublicKey
	_, _, _, err = ssh.NewClientConn(conn, addr, &ssh.ClientConfig{
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			presented = key
			return errHostKeyCaptured
		},
		Timeout: timeout,
	})

	if presented == nil {
		if ctx.Err() != nil {
			err = fmt.Errorf("%w (%v)", ctx.Err(), err)
		}
		return nil, i18n.WrapError(err, "errors.connector.hostkey_probe", addr)
	}
	return presented, nil
}

// connectKnownHost logs in with dial, which uses config, and checks the host
// key on the way. Looking at the key first takes a connection without a login,
// and OpenSSH blocks who makes many of those (PerSourcePenalties), so only a
// target that is unknown or presents another key goes through
// [resolveKnownHost]. It also returns the accepted host key and the known host
// to store.
func connectKnownHost(ctx context.Context, addr, user, knownHost string, userRequester connector.UserRequester, config *transport.ConnectionConfig, dial func() (deployerClient, error)) (deployerClient, ssh.PublicKey, string, error) {
	if pinned, _, _, _, err := ssh.ParseAuthorizedKey([]byte(knownHost)); err == nil {
		var changed atomic.Bool // a login given up may still be under way
		check := ssh.FixedHostKey(pinned)
		config.HostKeyCallback = func(host string, remote net.Addr, key ssh.PublicKey) error {
			err := check(host, remote, key)
			if err != nil {
				changed.Store(true)
			}
			return err
		}
		client, err := dial()
		if err == nil {
			return client, pinned, knownHost, nil
		}
		if !changed.Load() {
			return nil, nil, "", i18n.WrapError(err, "errors.connector.connect", user, addr)
		}
	}
	hostKey, knownHost, err := resolveKnownHost(ctx, addr, knownHost, userRequester, config.ConnectionTimeout)
	if err != nil {
		return nil, nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, "", err
	}
	config.HostKeyCallback = ssh.FixedHostKey(hostKey)
	client, err := dial()
	if err != nil {
		return nil, nil, "", i18n.WrapError(err, "errors.connector.connect", user, addr)
	}
	return client, hostKey, knownHost, nil
}

// resolveKnownHost pins the host key of the target at addr. It returns the key
// the connection must accept, always the one the target just presented, and
// the known host to store in the cache: the pinned one when the target still
// presents it, the newly presented one when the user trusts it, and the pinned
// one unchanged when the user allows the connection just this once.
//
// A cache with no known host is a target that has never been reached; it gets
// the same prompt as a mismatch, only worded as a first contact rather than a
// warning. Declining, cancelling, or having no one to ask aborts.
func resolveKnownHost(ctx context.Context, addr, knownHost string, userRequester connector.UserRequester, timeout time.Duration) (ssh.PublicKey, string, error) {
	presentedKey, err := hostKeyProbe(ctx, addr, timeout)
	if err != nil {
		return nil, "", err
	}
	presented := marshalKnownHost(presentedKey)

	if strings.TrimSpace(knownHost) == presented {
		return presentedKey, knownHost, nil
	}

	if userRequester == nil {
		return nil, "", knownHostError(addr, knownHost, presentedKey)
	}

	fingerprint := ssh.FingerprintSHA256(presentedKey)
	question := i18n.Text("connector.ssh.hostkey.unknown.question", addr, fingerprint)
	if strings.TrimSpace(knownHost) != "" {
		question = i18n.Text("connector.ssh.hostkey.mismatch.question", addr, fingerprint)
	}
	// The order must match hostKeyAllowOnce and hostKeyTrust.
	choices := []fmt.Stringer{
		i18n.Text("connector.ssh.hostkey.once"),
		i18n.Text("connector.ssh.hostkey.trust"),
	}

	switch userRequester.RequestChoice(question, choices) {
	case hostKeyAllowOnce:
		return presentedKey, knownHost, nil
	case hostKeyTrust:
		return presentedKey, presented, nil
	default:
		return nil, "", knownHostError(addr, knownHost, presentedKey)
	}
}

// knownHostError distinguishes a first contact from a key that changed under
// us: the latter is the one worth shouting about.
func knownHostError(addr, knownHost string, presented ssh.PublicKey) error {
	if strings.TrimSpace(knownHost) == "" {
		return i18n.NewError("errors.connector.hostkey_unknown", addr, ssh.FingerprintSHA256(presented))
	}
	return i18n.NewError("errors.connector.hostkey_mismatch", addr, ssh.FingerprintSHA256(presented))
}

// marshalKnownHost renders a host key the way the cache stores it: the
// authorized_keys wire format without the trailing newline MarshalAuthorizedKey
// appends, matching what the legacy known_hosts backfill wrote.
func marshalKnownHost(key ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}
