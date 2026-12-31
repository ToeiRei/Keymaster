// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package sshkey

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestParse_NormalLine(t *testing.T) {
	line := "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQDoDZQruqxMWp+ybCfiUJtkn6lSUpgjPYko4JzYmreBywUlwxgYu2q19dLQq7+mU7O0SWqj9AdcErijMtRHnGRrqmaZIEpPOnxoYqP7+zDkylrM70IeY/ZsRBiXDwgRs3Aqfhza9Z5B/CrZA0RQPPCdZ9GXaVo0jkdB2GNBkXZzwvUCryAB2RoTYCMD16R2tcKBI4dhlDUQ7cqNpcmDuQFgjHfwwdV+gD9D8cYGpMYhxfFARV/8sUYt2HUpgE7XbyqG31/pcDejrgzRQlPw9WMVUD6y/jj9nT4EJ+X0hnau8W2oTS8bA9lu8W4NLFSCKyYuSzsX+2zWf9nT9PuCEhPr test-key@example.com"
	alg, key, comment, _, err := Parse(line)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if alg != "ssh-rsa" {
		t.Fatalf("unexpected alg: %s", alg)
	}
	if key == "" {
		t.Fatalf("empty key data")
	}
	if comment != "test-key@example.com" {
		t.Fatalf("unexpected comment: %s", comment)
	}
}

func TestParse_WithOptions(t *testing.T) {
	line := "no-agent-forwarding,command=\"echo hi\" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKL6L0o1W6LpB6UwCenjfK3fesfmagi6B2MfVTBys/JM comment"
	alg, key, comment, _, err := Parse(line)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if alg != "ssh-ed25519" {
		t.Fatalf("unexpected alg: %s", alg)
	}
	if comment != "comment" {
		t.Fatalf("unexpected comment: %s", comment)
	}
	if key == "" {
		t.Fatalf("empty key data")
	}
}

func TestParse_Errors(t *testing.T) {
	if _, _, _, _, err := Parse(""); err == nil {
		t.Fatalf("expected error for empty line")
	}
	if _, _, _, _, err := Parse("just-some-text"); err == nil {
		t.Fatalf("expected error for no key type")
	}
	if _, _, _, _, err := Parse("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5key1 fake"); err == nil {
		t.Fatalf("expected error for undecodable key data")
	}
}

func authorizedLine(t *testing.T, key any) string {
	t.Helper()
	pub, ok := key.(ssh.PublicKey)
	if !ok {
		var err error
		if pub, err = ssh.NewPublicKey(key); err != nil {
			t.Fatal(err)
		}
	}
	return string(ssh.MarshalAuthorizedKey(pub))
}

func TestParse_Warnings(t *testing.T) {
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	strong, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	sshEd, err := ssh.NewPublicKey(edPub)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(edPriv)
	if err != nil {
		t.Fatal(err)
	}
	cert := &ssh.Certificate{Key: sshEd, CertType: ssh.UserCert, ValidPrincipals: []string{"alice"}, ValidBefore: ssh.CertTimeInfinity}
	if err := cert.SignCert(rand.Reader, signer); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		key  any
		want error
	}{
		{"ed25519", edPub, nil},
		{"rsa 2048", &strong.PublicKey, nil},
		{"rsa 1024", &weak.PublicKey, ErrWeakRSA},
		{"certificate", cert, ErrCertificate},
	} {
		algorithm, data, _, warning, err := Parse(authorizedLine(t, tc.key))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.want == nil && warning != nil || !errors.Is(warning, tc.want) {
			t.Fatalf("%s: warning = %v, want %v", tc.name, warning, tc.want)
		}
		if got, want := Weak(algorithm, data), errors.Is(tc.want, ErrWeakRSA); got != want {
			t.Errorf("%s: Weak() = %v, want %v", tc.name, got, want)
		}
	}
	if !Weak("ssh-dss", "") || Weak(ssh.KeyAlgoRSA, "not base64") {
		t.Error("Weak: DSA must be weak, undecodable RSA data not judged")
	}
}

func TestParseSerial_ValidAndInvalid(t *testing.T) {
	good := "# Keymaster Managed Keys (Serial: 42)"
	s, err := ParseSerial(good)
	if err != nil {
		t.Fatalf("ParseSerial failed: %v", err)
	}
	if s != 42 {
		t.Fatalf("unexpected serial: %d", s)
	}

	if _, err := ParseSerial("# Not the header"); err == nil {
		t.Fatalf("expected error for non-header line")
	}
}

func TestCheckHostKeyAlgorithm_FromTestKeys(t *testing.T) {
	// Use provided testdata public keys
	files := []struct {
		path          string
		expectWarning bool
	}{
		{"../../testdata/ssh_host_rsa_key.pub", true},
		{"../../testdata/ssh_host_ed25519_key.pub", false},
	}

	for _, f := range files {
		data, err := os.ReadFile(filepath.Clean(f.path))
		if err != nil {
			t.Fatalf("failed reading %s: %v", f.path, err)
		}
		pk, _, _, _, err := ssh.ParseAuthorizedKey(data)
		if err != nil {
			t.Fatalf("ssh.ParseAuthorizedKey failed for %s: %v", f.path, err)
		}
		warn := CheckHostKeyAlgorithm(pk)
		if f.expectWarning && warn == "" {
			t.Fatalf("expected warning for %s, got none", f.path)
		}
		if !f.expectWarning && warn != "" {
			t.Fatalf("did not expect warning for %s, got: %s", f.path, warn)
		}
	}
}

func TestPublicHalf(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	plain, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	locked, err := ssh.MarshalPrivateKeyWithPassphrase(key, "", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	for name, block := range map[string]*pem.Block{"plain": plain, "encrypted": locked} {
		if line, ok := PublicHalf(string(pem.EncodeToMemory(block))); !ok || line != want {
			t.Errorf("%s: %q, %t, want %q", name, line, ok, want)
		}
	}
	if line, ok := PublicHalf("ssh-ed25519 AAAA"); ok || line != "" {
		t.Errorf("a public key passes as a private one: %q", line)
	}
	_, data, _, _, err := Parse(want)
	if err != nil {
		t.Fatal(err)
	}
	if got := Fingerprint(data); got != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Errorf("fingerprint %q", got)
	}
	if got := Fingerprint("no base64!"); got != "" {
		t.Errorf("fingerprint of nothing: %q", got)
	}
}
