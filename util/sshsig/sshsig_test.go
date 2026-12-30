// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package sshsig

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func signers(t *testing.T) map[string]ssh.Signer {
	t.Helper()
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]ssh.Signer{}
	for name, key := range map[string]crypto.Signer{"ed25519": ed, "ecdsa": ec, "rsa": rs} {
		if out[name], err = ssh.NewSignerFromSigner(key); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestSignatures(t *testing.T) {
	all := signers(t)
	for name, s := range all {
		sig, err := Sign(s, "a@test", []byte("message"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := Verify(s.PublicKey(), "a@test", []byte("message"), sig); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if Verify(s.PublicKey(), "b@test", []byte("message"), sig) == nil {
			t.Errorf("%s: good for another namespace", name)
		}
		if Verify(s.PublicKey(), "a@test", []byte("other"), sig) == nil {
			t.Errorf("%s: good for another message", name)
		}
		if Verify(s.PublicKey(), "a@test", []byte("message"), nil) == nil {
			t.Errorf("%s: no signature is good", name)
		}
	}
	old, err := all["rsa"].(ssh.AlgorithmSigner).SignWithAlgorithm(rand.Reader, signed("a@test", []byte("message")), ssh.KeyAlgoRSA)
	if err != nil {
		t.Fatal(err)
	}
	if Verify(all["rsa"].PublicKey(), "a@test", []byte("message"), ssh.Marshal(old)) == nil {
		t.Error("SHA-1 is good")
	}
}

// OpenSSH has to agree on the format.
func TestOpenSSHAgrees(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen")
	}
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	if out, err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	sign := exec.Command(keygen, "-Y", "sign", "-n", "a@test", "-f", key)
	sign.Stdin = strings.NewReader("message")
	armored, err := sign.Output()
	if err != nil {
		t.Skipf("ssh-keygen cannot sign: %v", err)
	}
	private, err := os.ReadFile(key)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(signer.PublicKey(), "a@test", []byte("message"), unarmor(t, armored)); err != nil {
		t.Fatal(err)
	}
}

func unarmor(t *testing.T, armored []byte) []byte {
	t.Helper()
	block, _ := pem.Decode([]byte(strings.ReplaceAll(string(armored), "SSH SIGNATURE", "SIGNATURE")))
	if block == nil {
		t.Fatalf("no signature in %q", armored)
	}
	var file struct {
		Version                            uint32
		PublicKey                          []byte
		Namespace, Reserved, HashAlgorithm string
		Signature                          []byte
	}
	if err := ssh.Unmarshal(block.Bytes[len(Magic):], &file); err != nil {
		t.Fatal(err)
	}
	return file.Signature
}
