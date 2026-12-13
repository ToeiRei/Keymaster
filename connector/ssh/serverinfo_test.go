// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// stubNow fixes the clock [seen] reads.
func stubNow(t *testing.T, at time.Time) {
	t.Helper()
	old := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = old })
}

func TestOpenSSHVersion(t *testing.T) {
	for _, tc := range []struct {
		serverVersion string
		want          string
	}{
		{"SSH-2.0-OpenSSH_10.6", "10.6"},
		{"SSH-2.0-OpenSSH_7.2p2 Ubuntu-4ubuntu2.10", "7.2"},
		{"SSH-2.0-OpenSSH_6.6.1p1 Ubuntu-2ubuntu2.13", "6.6"},
		{"SSH-1.99-OpenSSH_5.3", "5.3"},
		{"SSH-2.0-OpenSSH_for_Windows_9.5", "9.5"},
		// other software and anything that does not parse is not judged
		{"SSH-2.0-dropbear_2022.83", ""},
		{"SSH-2.0-Cisco-1.25", ""},
		{"SSH-2.0-OpenSSH_", ""},
		{"SSH-2.0-OpenSSH_10", ""},
		{"SSH-2.0-OpenSSH_x.6", ""},
		{"SSH-2.0-OpenSSH_99999.1", ""},
		{"OpenSSH_10.6", ""},
		{"", ""},
	} {
		got := ""
		if release, ok := openSSHVersion(tc.serverVersion); ok {
			got = release.String()
		}
		if got != tc.want {
			t.Errorf("openSSHVersion(%q) = %q, want %q", tc.serverVersion, got, tc.want)
		}
	}
}

// The identification string comes from the remote host and ends up in a
// terminal, so nothing but the printable form RFC 4253 prescribes may pass.
func TestCleanServerVersion(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		keep     bool
	}{
		{"plain", "SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13", true},
		{"longest allowed", "SSH-" + strings.Repeat("a", maxServerVersionLen-4), true},
		{"too long", "SSH-" + strings.Repeat("a", maxServerVersionLen-3), false},
		{"escape sequence", "SSH-2.0-OpenSSH_9.6 \x1b[2J", false},
		{"newline", "SSH-2.0-OpenSSH_9.6\nfake line", false},
		{"carriage return", "SSH-2.0-OpenSSH_9.6\r", false},
		{"tab", "SSH-2.0-OpenSSH_9.6\tx", false},
		{"delete", "SSH-2.0-OpenSSH_9.6\x7f", false},
		{"nul", "SSH-2.0-OpenSSH_9.6\x00", false},
		{"non-ASCII", "SSH-2.0-OpenSSH_9.6 \u202egnp.exe", false},
		{"not a version", "HTTP/1.1 400 Bad Request", false},
		{"empty", "", false},
	} {
		want := ""
		if tc.keep {
			want = tc.in
		}
		if got := cleanServerVersion(tc.in); got != want {
			t.Errorf("%s: cleanServerVersion(%q) = %q, want %q", tc.name, tc.in, got, want)
		}
	}
}

func TestParseCache_LastSeen(t *testing.T) {
	c := &Connector{}
	hash := c.hashAuthorizedKeys("authorized_keys")
	at := time.Date(2026, 12, 13, 16, 2, 11, 0, time.UTC)

	want := cache{AuthorizedKeysHash: hash, LastSeen: &lastSeen{At: at, Addr: "host.example:22", ServerVersion: "SSH-2.0-OpenSSH_10.6", AuthKeyType: ssh.KeyAlgoED25519}}
	raw, err := want.Serialize()
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	parsed, err := c.ParseCache(raw)
	if err != nil {
		t.Fatalf("ParseCache(%q): %v", raw, err)
	}
	if got := parsed.(*cache); got.LastSeen == nil || *got.LastSeen != *want.LastSeen || got.AuthorizedKeysHash != hash {
		t.Fatalf("round trip changed the cache: got %+v (%+v), want %+v", got, got.LastSeen, want.LastSeen)
	}

	// What the target said is advice. A value that is malformed or unsafe to
	// show is dropped, and the rest of the cache stays usable.
	for name, tc := range map[string]struct {
		lastSeen string
		want     *lastSeen
	}{
		"written before the field existed": {``, nil},
		"null":                             {`,"last_seen":null`, nil},
		"wrong type":                       {`,"last_seen":"OpenSSH"`, nil},
		"bad time":                         {`,"last_seen":{"at":"yesterday","addr":"host.example:22"}`, nil},
		"no time":                          {`,"last_seen":{"addr":"host.example:22","server_version":"SSH-2.0-OpenSSH_10.6"}`, nil},
		"no address":                       {`,"last_seen":{"at":"2026-12-13T16:02:11Z","server_version":"SSH-2.0-OpenSSH_10.6"}`, nil},
		"control character in the address": {`,"last_seen":{"at":"2026-12-13T16:02:11Z","addr":"host\u001b[2J:22"}`, nil},
		"escape sequence in the version":   {`,"last_seen":{"at":"2026-12-13T16:02:11Z","addr":"host.example:22","server_version":"SSH-2.0-x\u001b[2J"}`, &lastSeen{At: at, Addr: "host.example:22"}},
		"key type that is none":            {`,"last_seen":{"at":"2026-12-13T16:02:11Z","addr":"host.example:22","auth_key_type":"ssh-ed25519 AAAA\n"}`, &lastSeen{At: at, Addr: "host.example:22"}},
		"other time zone":                  {`,"last_seen":{"at":"2026-12-13T17:02:11+01:00","addr":"host.example:22"}`, &lastSeen{At: at, Addr: "host.example:22"}},
	} {
		parsed, err := c.ParseCache(`{"authorized_keys_hash":"` + hash + `"` + tc.lastSeen + `}`)
		if err != nil {
			t.Errorf("%s: the cache must stay usable, got %v", name, err)
			continue
		}
		got := parsed.(*cache)
		if got.AuthorizedKeysHash != hash {
			t.Errorf("%s: hash lost: %+v", name, got)
		}
		if (got.LastSeen == nil) != (tc.want == nil) || got.LastSeen != nil && *got.LastSeen != *tc.want {
			t.Errorf("%s: last seen = %+v, want %+v", name, got.LastSeen, tc.want)
		}
	}
}

func TestDeployVerify_RecordWhatTheTargetReported(t *testing.T) {
	at := time.Date(2026, 12, 13, 16, 2, 11, 987654321, time.FixedZone("CET", 3600))
	stubNow(t, at)
	data, _ := rotationFixture(t)
	old := stubRotation(t, "", nil)
	old.serverVersion = "SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13"
	old.authKeyType = ssh.KeyAlgoED25519
	target := connector.ConnectionData{User: "root", Host: "host.example", Port: 22}
	want := lastSeen{At: at.UTC().Truncate(time.Second), Addr: "host.example:22", ServerVersion: old.serverVersion, AuthKeyType: ssh.KeyAlgoED25519}

	deployed, err := (&Connector{}).Deploy(context.Background(), data, target, nil, make(chan connector.Progress, 32))
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	if got := deployed.(*cache).LastSeen; got == nil || *got != want {
		t.Errorf("after deploy: last seen = %+v, want %+v", got, want)
	}

	// A version that is not safe to keep is left out, the rest is recorded.
	old.serverVersion = "SSH-2.0-OpenSSH_9.6 \x1b[2J"
	want.ServerVersion = ""
	_, verified, err := (&Connector{}).Verify(context.Background(), data, target, nil, make(chan connector.Progress, 32))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got := verified.(*cache).LastSeen; got == nil || *got != want {
		t.Errorf("after verify: last seen = %+v, want %+v", got, want)
	}
}

func TestRotateKey_StopsBeforeWritingWhenTheServerIsTooOld(t *testing.T) {
	for _, tc := range []struct {
		name          string
		serverVersion string
		authKeyType   string
		keyType       string
		refused       bool
	}{
		{"post-quantum on OpenSSH 7.2", "SSH-2.0-OpenSSH_7.2p2 Ubuntu-4ubuntu2.10", ssh.KeyAlgoED25519, "mldsa44-ed25519", true},
		{"post-quantum on OpenSSH 10.3", "SSH-2.0-OpenSSH_10.3", ssh.KeyAlgoED25519, "mldsa44-ed25519", true},
		{"Ed25519 on OpenSSH 5.3 reached through the agent", "SSH-2.0-OpenSSH_5.3", "", "", true},
		// 10.4 and 10.5 only know ssh-mldsa44-ed25519@openssh.com.
		{"post-quantum on OpenSSH 10.5", "SSH-2.0-OpenSSH_10.5", ssh.KeyAlgoED25519, "mldsa44-ed25519", true},
		{"post-quantum on OpenSSH 10.6", "SSH-2.0-OpenSSH_10.6", ssh.KeyAlgoED25519, "mldsa44-ed25519", false},
		{"P-384 on OpenSSH 7.2", "SSH-2.0-OpenSSH_7.2p2", ssh.KeyAlgoED25519, "ecdsa-p384", false},
		// other server software and a missing version are not judged
		{"post-quantum on Dropbear", "SSH-2.0-dropbear_2022.83", ssh.KeyAlgoED25519, "mldsa44-ed25519", false},
		{"post-quantum without a version", "", ssh.KeyAlgoED25519, "mldsa44-ed25519", false},
		// a login with the type outweighs what the version suggests
		{"same type that just logged in", "SSH-2.0-OpenSSH_5.3", ssh.KeyAlgoED25519, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, _ := rotationFixture(t)
			old := stubRotation(t, "# original\n", nil)
			old.serverVersion, old.authKeyType = tc.serverVersion, tc.authKeyType

			newSecret, newCache, err := rotate(data, tc.keyType)

			if !tc.refused {
				if err != nil {
					t.Fatalf("RotateKey: %v", err)
				}
				keyType, _, _ := strings.Cut(newSecret.(*secret).PublicKey, " ")
				if got := newCache.(*cache).LastSeen; got == nil || got.AuthKeyType != keyType || got.ServerVersion != tc.serverVersion || got.Addr != "host.example:22" {
					t.Fatalf("last seen = %+v, want the new key type %s and the version", got, keyType)
				}
				return
			}
			var localized *i18n.LocalizedError
			if !errors.As(err, &localized) || localized.MessageID() != "errors.connector.key_type_unsupported" {
				t.Fatalf("expected the key type to be refused, got %v", err)
			}
			if old.writes != 0 || newSecret != nil || newCache != nil {
				t.Fatalf("nothing may be written or returned: %d writes, secret %v, cache %v", old.writes, newSecret, newCache)
			}
			if !old.closed {
				t.Error("connection must be closed")
			}
		})
	}
}
