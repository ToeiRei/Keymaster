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
)

func TestHardeningLine(t *testing.T) {
	const key = "ssh-ed25519 AAAAkey"
	for _, tc := range []struct {
		h    hardening
		want string
	}{
		{hardening{}, `command="internal-sftp",no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty ssh-ed25519 AAAAkey do not remove`},
		{hardening{profileSFTPServer, "/usr/lib/sftp-server"}, `command="/usr/lib/sftp-server",no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty ssh-ed25519 AAAAkey do not remove`},
		{hardening{Profile: profileRestricted}, `no-port-forwarding,no-x11-forwarding,no-agent-forwarding,no-pty ssh-ed25519 AAAAkey do not remove`},
		{hardening{Profile: profilePlain}, `ssh-ed25519 AAAAkey do not remove`},
	} {
		if got := tc.h.line(key, sshInternalKeyComment); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.h.profile(), got, tc.want)
		}
		if err := tc.h.validate(); err != nil {
			t.Errorf("%s: %v", tc.h.profile(), err)
		}
	}
}

func TestHardeningValidate(t *testing.T) {
	for name, h := range map[string]hardening{
		"unknown profile":          {Profile: "shell"},
		"relative path":            {profileSFTPServer, "sftp-server"},
		"no path":                  {Profile: profileSFTPServer},
		"quote breaks the command": {profileSFTPServer, `/bin/sh",`},
		"backslash":                {profileSFTPServer, `/x\"`},
		"control character":        {profileSFTPServer, "/usr/lib/sftp-server\n"},
		"path for another profile": {profileRestricted, "/usr/lib/sftp-server"},
	} {
		if err := h.validate(); err == nil {
			t.Errorf("%s: %+v must be refused", name, h)
		}
	}
}

// Secrets stored before hardening existed keep their line, byte for byte, and
// a default secret stores no hardening at all.
func TestHardening_StoredSecretsUnchanged(t *testing.T) {
	c := &Connector{}
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := c.ParseSecretFromValues(map[string]string{"private_key": privateKey, "key_line": profileSFTP, "sftp_server_path": "/left/over"})
	if err != nil {
		t.Fatalf("ParseSecretFromValues: %v", err)
	}
	raw, err := parsed.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "hardening") {
		t.Fatalf("a default secret must not store hardening: %s", raw)
	}
	s := parsed.(*secret)
	if got, want := s.Hardening.line(s.PublicKey, sshInternalKeyComment), sshInternalKeyOptions+" "+s.PublicKey+" "+sshInternalKeyComment; got != want {
		t.Fatalf("line changed: %q", got)
	}
}

func TestParseSecretFromValues_Hardening(t *testing.T) {
	c := &Connector{}
	privateKey, err := generateTestPrivateKeyPEM()
	if err != nil {
		t.Fatal(err)
	}
	values := func(profile, path string) map[string]string {
		return map[string]string{"private_key": privateKey, "key_line": profile, "sftp_server_path": path}
	}

	parsed, err := c.ParseSecretFromValues(values(profileSFTPServer, " /usr/lib/sftp-server "))
	if err != nil {
		t.Fatalf("sftp-server: %v", err)
	}
	if got := parsed.(*secret).Hardening; got != (hardening{profileSFTPServer, "/usr/lib/sftp-server"}) {
		t.Fatalf("hardening = %+v", got)
	}
	roundTrip := func(s connector.Secret) hardening {
		raw, err := s.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		back, err := c.ParseSecret(raw)
		if err != nil {
			t.Fatalf("ParseSecret(%s): %v", raw, err)
		}
		return back.(*secret).Hardening
	}
	if got := roundTrip(parsed); got != parsed.(*secret).Hardening {
		t.Fatalf("round trip changed the hardening: %+v", got)
	}

	// A path left in the form after picking another profile means nothing.
	parsed, err = c.ParseSecretFromValues(values(profilePlain, "/usr/lib/sftp-server"))
	if err != nil || parsed.(*secret).Hardening != (hardening{Profile: profilePlain}) {
		t.Fatalf("plain: %+v, %v", parsed, err)
	}

	for name, v := range map[string]map[string]string{
		"sftp-server without a path": values(profileSFTPServer, ""),
		"unknown profile":            values("telnet", ""),
	} {
		if _, err := c.ParseSecretFromValues(v); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}

// Every place that finds Keymaster's own line finds it in every profile.
func TestHardening_OwnLineIsFoundInEveryProfile(t *testing.T) {
	c := &Connector{}
	_, publicKey := rotationFixture(t)
	user := testAuthorizedKeyLine(t, "alice")
	old := strings.TrimSpace(testAuthorizedKeyLine(t, ""))
	for _, profile := range hardeningProfiles {
		h := hardening{Profile: profile}
		if profile == profileSFTPServer {
			h.SFTPServerPath = "/usr/lib/sftp-server"
		}
		content := c.withRetiringKey(c.makeAuthorizedKeys("", 1, h, publicKey, nil), h, publicKey, old) + user + "\n"

		if remaining, removed := c.withoutManagedBlock(content, publicKey); !removed || remaining != user+"\n" {
			t.Errorf("%s: decommission left %q (removed %v)", profile, remaining, removed)
		}
		// a plain system line could be a user's key, so the review offers it
		wantRecords := 1
		if profile == profilePlain {
			wantRecords = 2
		}
		records, skipped := parseExistingKeys(content)
		if len(records) != wantRecords || records[len(records)-1].Comment != "alice" || len(skipped) != 0 {
			t.Errorf("%s: onboarding would import %+v, skip %q", profile, records, skipped)
		}
	}
}

func TestHardeningFor(t *testing.T) {
	for version, want := range map[string]string{
		"SSH-2.0-OpenSSH_10.0p2 Debian-5":       profileSFTP,
		"SSH-2.0-PKIX_SSH[20.1] OpenSSH_10.6p2": profileSFTP,
		"SSH-2.0-dropbear_2025.89":              profileSFTPServer,
		"SSH-2.0-TinySSH_20250501":              profilePlain,
		"SSH-2.0-wolfSSHv1.6.0":                 profilePlain,
		"SSH-2.0-AsyncSSH_2.20.0":               "",
		"":                                      "",
	} {
		h, known := hardeningFor(version)
		if want == "" {
			if known {
				t.Errorf("%q: unknown server got %+v", version, h)
			}
			continue
		}
		if !known || h.profile() != want {
			t.Errorf("%q: got %+v (known %v), want %s", version, h, known, want)
		}
	}
}

// A temporary key has to expire on its own; only OpenSSH is known to see to
// that, so a transfer from any other profile stops before connecting.
func TestPrepareTransfer_NeedsExpiry(t *testing.T) {
	data, _ := rotationFixture(t)
	data.Secret.(*secret).Hardening = hardening{Profile: profilePlain}
	old := stubRotation(t, "# original\n", nil)

	_, err := (&Connector{}).PrepareTransfer(context.Background(), data, connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, time.Now().Add(time.Hour), nil, make(chan connector.Progress, 16))
	if le, ok := errors.AsType[*i18n.LocalizedError](err); !ok || le.MessageID() != "errors.connector.transfer_needs_expiry" {
		t.Fatalf("err = %v", err)
	}
	if old.writes != 0 {
		t.Fatal("nothing may be written")
	}
}

func TestRotateKey_KeepsHardening(t *testing.T) {
	data, _ := rotationFixture(t)
	h := hardening{profileSFTPServer, "/usr/lib/sftp-server"}
	data.Secret.(*secret).Hardening = h
	host := stubRotation(t, "# original\n", nil)

	newSecret, _, err := rotate(data, "")
	if err != nil {
		t.Fatalf("RotateKey: %v", err)
	}
	s := newSecret.(*secret)
	if s.Hardening != h {
		t.Fatalf("hardening lost: %+v", s.Hardening)
	}
	if !strings.Contains(host.deployed, h.line(s.PublicKey, sshInternalKeyComment)) || !strings.Contains(host.deployed, h.line(data.Secret.(*secret).PublicKey, sshRetiringKeyComment)) {
		t.Fatalf("both keys must be written with the account's hardening:\n%s", host.deployed)
	}
}
