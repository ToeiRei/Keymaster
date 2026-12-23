// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client_test

import (
	"context"
	"crypto/ed25519"
	"encoding/pem"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	_ "github.com/toeirei/keymaster/v2/connector/ssh"
)

// encryptedKey is a new OpenSSH private key, encrypted with pass.
func encryptedKey(t *testing.T, pass string) string {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(pass))
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block))
}

func TestEditorsNeverSeeTheStoredKey(t *testing.T) {
	ctx := context.Background()
	key, newKey := encryptedKey(t, "SECRET-PASS"), encryptedKey(t, "SECRET-PASS")
	cl := testui.NewClient()
	a, err := client.AddAccount(ctx, cl, client.AccountData{"root", "h.example", 22, "", "ssh",
		map[string]string{"private_key": key, "passphrase": "SECRET-PASS"}, nil})
	if err != nil {
		t.Fatal(err)
	}
	fields, err := cl.ConnectorSecretFields("ssh")
	if err != nil {
		t.Fatal(err)
	}
	stored := client.SecretValues(a.ConnectorSecret)
	form := client.SecretTemplate(fields, stored)
	if form["private_key"] != "" || form["passphrase"] != "" {
		t.Fatalf("editor filled with credentials: %v", form)
	}
	for _, f := range fields {
		if f.Key == "private_key" && !client.SecretKept(f, stored) {
			t.Fatal("stored key not marked as kept")
		}
	}

	// saved with the credentials left empty, the stored ones stay
	if _, err := client.EditAccount(ctx, cl, a.Id, client.AccountData{"admin", "h.example", 22, "", "ssh", form, nil}); err != nil {
		t.Fatal(err)
	}
	got, _ := cl.GetAccount(ctx, a.Id)
	if v := client.SecretValues(got.ConnectorSecret); v["private_key"] != key || v["passphrase"] != "SECRET-PASS" || got.Username != "admin" {
		t.Fatalf("after edit %q, secret %v", got.Username, v)
	}

	// a new key replaces the stored one
	form["private_key"] = newKey
	if _, err := client.EditAccount(ctx, cl, a.Id, client.AccountData{"admin", "h.example", 22, "", "ssh", form, nil}); err != nil {
		t.Fatal(err)
	}
	got, _ = cl.GetAccount(ctx, a.Id)
	if v := client.SecretValues(got.ConnectorSecret); v["private_key"] != newKey || v["passphrase"] != "SECRET-PASS" {
		t.Fatalf("replaced key lost: %v", v)
	}
}

func TestKeepSecretLeavesEditedAlone(t *testing.T) {
	fields := []client.SecretField{{Key: "k", Sensitive: true}, {Key: "p"}}
	edited := map[string]string{"k": "", "p": ""}
	got := client.KeepSecret(fields, map[string]string{"k": "old", "p": "old"}, edited)
	if got["k"] != "old" || got["p"] != "" || edited["k"] != "" {
		t.Fatalf("kept %v, edited %v", got, edited)
	}
}
