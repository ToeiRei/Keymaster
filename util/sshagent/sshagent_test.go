// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package sshagent

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"testing"

	"github.com/toeirei/keymaster/v2/util/sshsig"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func TestBorrowedKeysSign(t *testing.T) {
	keyring := agent.NewKeyring()
	_, edwards, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []any{&edwards, rsaKey} {
		if err := keyring.Add(agent.AddedKey{PrivateKey: key}); err != nil {
			t.Fatal(err)
		}
	}

	signers, err := Signers(Lend(keyring))
	if err != nil || len(signers) != 2 {
		t.Fatalf("%d signers, %v", len(signers), err)
	}
	data := []byte("challenge")
	for i, algorithm := range []string{"", ssh.KeyAlgoRSASHA512} {
		signature, err := signers[i].(ssh.AlgorithmSigner).SignWithAlgorithm(nil, data, algorithm)
		if err != nil {
			t.Fatal(err)
		}
		if algorithm != "" && signature.Format != algorithm {
			t.Errorf("signed with %s, want %s", signature.Format, algorithm)
		}
		if err := signers[i].PublicKey().Verify(data, signature); err != nil {
			t.Error(err)
		}
	}
}

func TestALentAgentSignsNoLoginOnTheServer(t *testing.T) {
	keyring := agent.NewKeyring()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := keyring.Add(agent.AddedKey{PrivateKey: &key}); err != nil {
		t.Fatal(err)
	}
	signers, err := Signers(Lend(keyring))
	if err != nil || len(signers) != 1 {
		t.Fatalf("%d signers, %v", len(signers), err)
	}
	if _, err := sshsig.Sign(signers[0], "login@keymaster", []byte("challenge")); err == nil {
		t.Error("a host that borrows the agent can log in as the device")
	}
}
