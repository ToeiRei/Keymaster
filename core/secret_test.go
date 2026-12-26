// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
	"golang.org/x/crypto/ssh"
)

const secretPassphrase = "SECRET-PASSPHRASE"

func encryptedKey(t *testing.T) string {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(private, "", []byte(secretPassphrase))
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block))
}

func storedSecret(t *testing.T, c *Core, id api.AccountId) string {
	t.Helper()
	stored, err := c.accountConnectorState(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return stored.ConnectorSecret
}

// No account leaves the core with a credential in it, whatever returned it.
func TestAccountsCarryNoCredentials(t *testing.T) {
	ctx := t.Context()
	c, err := OpenMemory("test.keymaster.secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(t.Context()) })
	private := encryptedKey(t)
	secret := map[string]string{"private_key": private, "passphrase": secretPassphrase}
	line := strings.Split(private, "\n")[2]

	returned := map[string][]api.Account{}
	one := func(name string, a api.Account, err error) api.Account {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		returned[name] = []api.Account{a}
		return a
	}
	many := func(name string, as []api.Account, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		returned[name] = as
	}
	key, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIF6zSnMQDTAFxbMSVv0fCwEYvJ1gQ8s0M5bJbQ9L3tAq", "me", "", api.PublicKey{}.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateRule(ctx, api.Rule{PublicKeyId: key.Id}); err != nil {
		t.Fatal(err)
	}
	a, err := c.CreateAccount(ctx, "root", "one", 22, "", "ssh", secret)
	id := one("CreateAccount", a, err).Id
	a, err = c.AddAccount(ctx, api.AccountData{"root", "two", 22, "", "ssh", secret, nil, nil})
	one("AddAccount", a, err)
	a, err = c.UpdateAccount(ctx, id, "root", "one", 22, "", "ssh", secret)
	one("UpdateAccount", a, err)
	a, err = c.EditAccount(ctx, id, api.AccountData{"root", "one", 22, "", "ssh", nil, nil, nil})
	one("EditAccount", a, err)
	a, err = c.SetAccountActive(ctx, id, true)
	one("SetAccountActive", a, err)
	a, err = c.GetAccount(ctx, id)
	one("GetAccount", a, err)
	as, err := c.GetAccounts(ctx, id)
	many("GetAccounts", as, err)
	as, err = c.ListAccounts(ctx)
	many("ListAccounts", as, err)
	as, err = c.ListAccountsDirty(ctx)
	many("ListAccountsDirty", as, err)
	as, err = c.ListKeyAccounts(ctx, key.Id, true)
	many("ListKeyAccounts", as, err)

	for name, accounts := range returned {
		if len(accounts) == 0 {
			t.Errorf("%s returned no account", name)
		}
		if text := fmt.Sprintf("%#v", accounts); strings.Contains(text, secretPassphrase) || strings.Contains(text, line) {
			t.Errorf("%s returns a credential", name)
		}
		for _, account := range accounts {
			for _, f := range account.ConnectorSecret {
				if f.Sensitive != f.IsSet {
					t.Errorf("%s: field %s is sensitive %t, set %t", name, f.Key, f.Sensitive, f.IsSet)
				}
			}
		}
	}
}

func TestEditAccountKeepsAndClearsCredentials(t *testing.T) {
	ctx := t.Context()
	c, err := OpenMemory("test.keymaster.secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(t.Context()) })
	d := api.AccountData{"root", "one", 22, "", "ssh", map[string]string{"private_key": encryptedKey(t), "passphrase": secretPassphrase}, nil, nil}
	a, err := c.AddAccount(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	before := storedSecret(t, c, a.Id)

	d.Host, d.Secret = "two", map[string]string{"private_key": "", "passphrase": ""}
	if _, err := c.EditAccount(ctx, a.Id, d); err != nil {
		t.Fatal(err)
	}
	if after := storedSecret(t, c, a.Id); after != before {
		t.Fatal("the empty fields did not keep the stored secret")
	}

	// a key without a passphrase refuses the stored one
	d.Secret = map[string]string{"private_key": testPrivateKeyPEM(t)}
	d.ClearSecret = []string{"passphrase"}
	if _, err := c.EditAccount(ctx, a.Id, d); err != nil {
		t.Fatal(err)
	}
	if after := storedSecret(t, c, a.Id); after == before || strings.Contains(after, secretPassphrase) {
		t.Fatal("the passphrase was not cleared")
	}
}
