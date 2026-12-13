// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file records what a target said about itself the last time Keymaster
// logged in.
package ssh

import (
	"encoding/json"
	"strings"
	"time"
	"unicode"
)

// maxServerVersionLen is the longest identification string RFC 4253 section
// 4.2 allows, including the line ending.
const maxServerVersionLen = 255

// maxKeyTypeLen bounds a stored key type name; the longest one in use,
// "webauthn-sk-ecdsa-sha2-nistp256@openssh.com", has 43 characters.
const maxKeyTypeLen = 64

// now is the clock, a seam for tests.
var now = time.Now

// lastSeen is what a target reported the last time Keymaster logged in to it.
// It is advice: nothing in it is needed to reach the target, so a value that
// does not parse is dropped instead of failing the cache.
type lastSeen struct {
	// At is when the login happened, in UTC.
	At time.Time `json:"at"`
	// Addr is the address that was reached. The cache outlives an edit of the
	// account's host, so a reader must ignore an entry for another address.
	Addr string `json:"addr"`
	// ServerVersion is the identification string of the SSH server, such as
	// "SSH-2.0-OpenSSH_9.6". Empty if the server sent none that can be stored.
	ServerVersion string `json:"server_version,omitempty"`
	// AuthKeyType is the type of the system key that logged in, which the
	// target therefore accepts. Empty if another credential was used.
	AuthKeyType string `json:"auth_key_type,omitempty"`
}

// UnmarshalJSON never fails: a malformed entry becomes the zero value, which
// [lastSeen.sanitized] drops.
func (s *lastSeen) UnmarshalJSON(raw []byte) error {
	type plain lastSeen
	var parsed plain
	if err := json.Unmarshal(raw, &parsed); err != nil {
		parsed = plain{}
	}
	*s = lastSeen(parsed)
	return nil
}

// sanitized returns the entry with everything removed that must not be shown
// or relied on, or nil if nothing usable is left.
func (s *lastSeen) sanitized() *lastSeen {
	if s == nil || s.At.IsZero() || s.Addr == "" || strings.ContainsFunc(s.Addr, unicode.IsControl) {
		return nil
	}
	return &lastSeen{
		At:            s.At.UTC(),
		Addr:          s.Addr,
		ServerVersion: cleanServerVersion(s.ServerVersion),
		AuthKeyType:   cleanKeyType(s.AuthKeyType),
	}
}

// seen describes the target behind client as of now. authKeyType is the type
// of the system key that is known to have logged in, or empty.
func seen(addr string, client deployerClient, authKeyType string) *lastSeen {
	return &lastSeen{
		At:            now().UTC().Truncate(time.Second),
		Addr:          addr,
		ServerVersion: cleanServerVersion(client.ServerVersion()),
		AuthKeyType:   cleanKeyType(authKeyType),
	}
}

// cleanServerVersion returns the identification string a server sent if it is
// safe to store and to show, and an empty string otherwise. The string comes
// from the remote host: only printable ASCII in the form RFC 4253 section 4.2
// prescribes is kept, so it cannot carry terminal control sequences.
func cleanServerVersion(version string) string {
	if len(version) > maxServerVersionLen || !strings.HasPrefix(version, "SSH-") {
		return ""
	}
	for i := 0; i < len(version); i++ {
		if version[i] < 0x20 || version[i] > 0x7e {
			return ""
		}
	}
	return version
}

// cleanKeyType returns name if it looks like a public key algorithm name, and
// an empty string otherwise.
func cleanKeyType(name string) string {
	if len(name) > maxKeyTypeLen {
		return ""
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.', r == '@', r == '_':
		default:
			return ""
		}
	}
	return name
}
