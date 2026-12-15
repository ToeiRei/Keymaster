// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
)

func TestCacheFindings(t *testing.T) {
	at := time.Date(2026, 12, 13, 16, 2, 11, 0, time.UTC)
	tested := &probeResult{At: at, Accepted: "ed25519", Restriction: profileSFTP}
	untestable := &probeResult{At: at, Refused: "ed25519"}
	seen := func(version, authKeyType string, probe *probeResult) *cache {
		return &cache{LastSeen: &lastSeen{At: at, Addr: "h:22", ServerVersion: version, AuthKeyType: authKeyType, Probe: probe}}
	}
	plain := &secret{Hardening: hardening{Profile: profilePlain}}
	dropbearPath := &secret{Hardening: hardening{profileSFTPServer, "/usr/lib/sftp-server"}}
	f := func(code, detail string) connector.Finding { return connector.Finding{code, detail} }

	for _, tc := range []struct {
		name   string
		cache  *cache
		secret connector.Secret
		want   []connector.Finding
	}{
		{"never seen, default line", &cache{}, &secret{}, nil},
		{"never seen, plain line", &cache{}, plain, []connector.Finding{f(connector.FindingWeakKeyLine, profilePlain)}},
		{"OpenSSH with the system key", seen("SSH-2.0-OpenSSH_10.0", "ed25519", nil), &secret{}, nil},
		{"logged in with the agent", seen("SSH-2.0-OpenSSH_10.0", "", nil), nil, []connector.Finding{f(connector.FindingForeignLogin, "")}},
		{"Dropbear untested", seen("SSH-2.0-dropbear_2025.89", "ed25519", nil), dropbearPath,
			[]connector.Finding{f(connector.FindingUnusualServer, "dropbear_2025.89"), f(connector.FindingUntested, "dropbear_2025.89")}},
		{"Dropbear tested", seen("SSH-2.0-dropbear_2025.89", "ed25519", tested), dropbearPath,
			[]connector.Finding{f(connector.FindingUnusualServer, "dropbear_2025.89")}},
		{"test found nothing", seen("SSH-2.0-OpenSSH_10.0", "ed25519", untestable), &secret{},
			[]connector.Finding{f(connector.FindingNothingWorks, "")}},
	} {
		if got := tc.cache.Findings(tc.secret); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Findings() = %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := seen("SSH-2.0-OpenSSH_10.0", "", nil).SeenAt(); !got.Equal(at) {
		t.Errorf("SeenAt() = %v, want %v", got, at)
	}
	if got := (&cache{}).SeenAt(); !got.IsZero() {
		t.Errorf("never seen: SeenAt() = %v", got)
	}
}

func TestSecretKeyType(t *testing.T) {
	for _, tc := range []struct{ publicKey, want string }{
		{"ssh-ed25519 AAAA comment", "ed25519"},
		{"ssh-rsa AAAA", "rsa"},
		{"ecdsa-sha2-nistp256 AAAA", "ecdsa-p256"},
		{"ssh-dss AAAA", "ssh-dss"},
		{"", ""},
		{"\x1b[2J AAAA", ""},
	} {
		if got := (&secret{PublicKey: tc.publicKey}).KeyType(); got != tc.want {
			t.Errorf("KeyType(%q) = %q, want %q", tc.publicKey, got, tc.want)
		}
	}
}
