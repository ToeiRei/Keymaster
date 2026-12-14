// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/pem"
	"fmt"
	"log"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/connector"
	_ "github.com/toeirei/keymaster/v2/connector/mock" // tests drive the client through the mock connector
)

// testPrivateKeyPEM returns a freshly generated, unencrypted OpenSSH private
// key. The ssh connector derives the account's public key when the secret is
// built, so the smoke test needs real key material.
func testPrivateKeyPEM(t *testing.T) string {
	t.Helper()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	block, err := ssh.MarshalPrivateKey(privateKey, "")
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	return string(pem.EncodeToMemory(block))
}

func TestPublicKeyDescriptionsAndDuplicateComments(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.key-description")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })
	first, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8", "root@PVE", "rack one", time.Time{})
	if err != nil || first.Description != "rack one" {
		t.Fatalf("create first: %+v, %v", first, err)
	}
	second, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGt5xX5qCVI5KCwEgY6WES8/A6QAG6l6VkwjhSo/HqX8", "root@PVE", "rack two", time.Time{})
	if err != nil {
		t.Fatalf("create second with same comment: %v", err)
	}
	updated, err := c.UpdatePublicKey(ctx, second.Id, second.Comment, "updated", time.Time{})
	if err != nil || updated.Description != "updated" {
		t.Fatalf("update: %+v, %v", updated, err)
	}
	keys, err := c.ListPublicKeys(ctx)
	if err != nil || len(keys) != 2 || keys[0].Description != "rack one" || keys[1].Description != "updated" {
		t.Fatalf("list: %+v, %v", keys, err)
	}
	read, err := c.GetPublicKey(ctx, first.Id)
	if err != nil || read.Description != "rack one" {
		t.Fatalf("read: %+v, %v", read, err)
	}
}

// TestSmokeCRUD exercises the basic CRUD happy path against an in-memory SQLite
// database created by the vendored migrations.
func TestSmokeCRUD(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.smoke_test")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	// account
	acc, err := c.CreateAccount(ctx, "root", "example.com", 22, "", "ssh", map[string]string{
		"private_key": testPrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if acc.Host != "example.com" || acc.Port != 22 {
		t.Fatalf("account host/port not persisted: %+v", acc)
	}

	// non-global key with an expiry
	future := time.Now().Add(24 * time.Hour)
	key1, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8 alice", "alice", "", future)
	if err != nil {
		t.Fatalf("CreatePublicKey key1: %v", err)
	}
	if key1.AllAccounts || key1.ExpiresAt.IsZero() || key1.Data == "" {
		t.Fatalf("key1 not persisted correctly: %+v", key1)
	}

	// key for all accounts with no expiry
	key2, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGt5xX5qCVI5KCwEgY6WES8/A6QAG6l6VkwjhSo/HqX8 bob", "bob", "", time.Time{})
	if err != nil {
		t.Fatalf("CreatePublicKey key2: %v", err)
	}
	if err := c.SetPublicKeyAllAccounts(ctx, key2.Id, true); err != nil {
		t.Fatalf("SetPublicKeyAllAccounts key2: %v", err)
	}
	if key2, err = c.GetPublicKey(ctx, key2.Id); err != nil || !key2.AllAccounts {
		t.Fatalf("key2 should be global: %+v", key2)
	}

	// link account <-> key1 (direct 1:1)
	link, err := c.CreateLink(ctx, acc.Id, key1.Id, future)
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	if link.PublicKeyId != key1.Id || link.AccountId != acc.Id {
		t.Fatalf("link wrong: %+v", link)
	}

	// linked keys for account = linked key1 + global key2
	linked, err := c.ListPublicKeysLinkedToAccount(ctx, acc.Id, false)
	if err != nil {
		t.Fatalf("ListPublicKeysLinkedToAccount: %v", err)
	}
	if len(linked) != 2 {
		t.Fatalf("expected 2 linked keys (linked + global), got %d: %+v", len(linked), linked)
	}

	// accounts linked to the global key = all accounts
	accsForGlobal, err := c.ListAccountsLinkedToPublicKey(ctx, key2.Id, false)
	if err != nil {
		t.Fatalf("ListAccountsLinkedToPublicKey(global): %v", err)
	}
	if len(accsForGlobal) != 1 {
		t.Fatalf("expected global key to reach 1 account, got %d", len(accsForGlobal))
	}

	// accounts linked to key1 = the one account
	accsForKey1, err := c.ListAccountsLinkedToPublicKey(ctx, key1.Id, false)
	if err != nil {
		t.Fatalf("ListAccountsLinkedToPublicKey(key1): %v", err)
	}
	if len(accsForKey1) != 1 || accsForKey1[0].Id != acc.Id {
		t.Fatalf("expected key1 linked to acc, got %+v", accsForKey1)
	}

	// link listings
	if ls, err := c.ListLinksForAccount(ctx, acc.Id, false); err != nil || len(ls) != 1 {
		t.Fatalf("ListLinksForAccount: len=%d err=%v", len(ls), err)
	}
	if ls, err := c.ListLinksForPublicKey(ctx, key1.Id, false); err != nil || len(ls) != 1 {
		t.Fatalf("ListLinksForPublicKey: len=%d err=%v", len(ls), err)
	}

	// all keys
	if all, err := c.ListPublicKeys(ctx); err != nil || len(all) != 2 {
		t.Fatalf("ListPublicKeys: len=%d err=%v", len(all), err)
	}

	// an expired global key must NOT count as linked/reaching accounts unless expired=true
	pastGlobal := time.Now().Add(-1 * time.Hour)
	expiredGlobal, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINrb0YSi1Sbx691cBv2tk1myKHWbTX951maJ+iVKrYVG carol", "carol", "", pastGlobal)
	if err != nil {
		t.Fatalf("CreatePublicKey expiredGlobal: %v", err)
	}
	if err := c.SetPublicKeyAllAccounts(ctx, expiredGlobal.Id, true); err != nil {
		t.Fatalf("SetPublicKeyAllAccounts expiredGlobal: %v", err)
	}
	// account now sees: linked key1 + active global key2 (expired global key3 excluded)
	if linked, err := c.ListPublicKeysLinkedToAccount(ctx, acc.Id, false); err != nil || len(linked) != 2 {
		t.Fatalf("expired global key must be excluded (expired=false): len=%d err=%v", len(linked), err)
	}
	// with expired=true the expired global key is included
	if linked, err := c.ListPublicKeysLinkedToAccount(ctx, acc.Id, true); err != nil || len(linked) != 3 {
		t.Fatalf("expired global key must be included (expired=true): len=%d err=%v", len(linked), err)
	}
	// an expired global key reaches no accounts when expired=false, all when expired=true
	if accs, err := c.ListAccountsLinkedToPublicKey(ctx, expiredGlobal.Id, false); err != nil || len(accs) != 0 {
		t.Fatalf("expired global key should reach 0 accounts (expired=false): len=%d err=%v", len(accs), err)
	}
	if accs, err := c.ListAccountsLinkedToPublicKey(ctx, expiredGlobal.Id, true); err != nil || len(accs) != 1 {
		t.Fatalf("expired global key should reach all accounts (expired=true): len=%d err=%v", len(accs), err)
	}
	if err := c.DeletePublicKeys(ctx, expiredGlobal.Id); err != nil {
		t.Fatalf("cleanup expiredGlobal: %v", err)
	}

	// expiry filter: an expired link is excluded unless expired=true
	past := time.Now().Add(-1 * time.Hour)
	if _, err := c.UpdateLink(ctx, acc.Id, key1.Id, past); err != nil {
		t.Fatalf("UpdateLink: %v", err)
	}
	if ls, err := c.ListLinksForAccount(ctx, acc.Id, false); err != nil || len(ls) != 0 {
		t.Fatalf("expired link should be filtered when expired=false: len=%d err=%v", len(ls), err)
	}
	if ls, err := c.ListLinksForAccount(ctx, acc.Id, true); err != nil || len(ls) != 1 {
		t.Fatalf("expired link should be included when expired=true: len=%d err=%v", len(ls), err)
	}

	// delete link
	if err := c.DeleteLink(ctx, acc.Id, key1.Id); err != nil {
		t.Fatalf("DeleteLink: %v", err)
	}
	if _, err := c.GetLink(ctx, acc.Id, key1.Id); err == nil {
		t.Fatalf("expected GetLink to fail after delete")
	}

	// update a public key (comment + expiry); the all-accounts rule stays
	updated, err := c.UpdatePublicKey(ctx, key2.Id, "bob2", "", time.Time{})
	if err != nil {
		t.Fatalf("UpdatePublicKey: %v", err)
	}
	if updated.Comment != "bob2" || !updated.AllAccounts || !updated.ExpiresAt.IsZero() {
		t.Fatalf("UpdatePublicKey not applied: %+v", updated)
	}
}

// TestSetAccountActive checks that deactivating an account persists and drops
// it from the dirty list, so bulk deploys skip it, and that unknown ids fail.
func TestSetAccountActive(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.set_active")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	acc, err := c.CreateAccount(ctx, "root", "example.com", 22, "", "ssh", map[string]string{
		"private_key": testPrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if !acc.IsActive {
		t.Fatalf("new account should be active: %+v", acc)
	}
	if dirty, err := c.ListAccountsDirty(ctx); err != nil || len(dirty) != 1 {
		t.Fatalf("active account should be dirty: len=%d err=%v", len(dirty), err)
	}

	acc, err = c.SetAccountActive(ctx, acc.Id, false)
	if err != nil || acc.IsActive {
		t.Fatalf("SetAccountActive(false): %+v err=%v", acc, err)
	}
	if dirty, err := c.ListAccountsDirty(ctx); err != nil || len(dirty) != 0 {
		t.Fatalf("inactive account should not be listed as dirty: len=%d err=%v", len(dirty), err)
	}

	if _, err := c.SetAccountActive(ctx, acc.Id+100, true); err == nil {
		t.Fatalf("expected error for unknown account")
	}
}

// TestAccountDescription checks that the description is stored on create and
// replaced on update.
func TestAccountDescription(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.description")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	secret := map[string]string{"private_key": testPrivateKeyPEM(t)}
	acc, err := c.CreateAccount(ctx, "root", "10.0.0.5", 22, "mail server", "ssh", secret)
	if err != nil || acc.Description != "mail server" {
		t.Fatalf("CreateAccount: %+v err=%v", acc, err)
	}

	if _, err := c.UpdateAccount(ctx, acc.Id, "root", "10.0.0.5", 22, "mail server (old)", "ssh", secret); err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}
	got, err := c.GetAccount(ctx, acc.Id)
	if err != nil || got.Description != "mail server (old)" {
		t.Fatalf("GetAccount: %+v err=%v", got, err)
	}
}

// TestListOrdering checks that keys are listed by comment and accounts by
// numeric IP.
func TestListOrdering(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.ordering")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	secret := map[string]string{"private_key": testPrivateKeyPEM(t)}
	for _, h := range []string{"10.0.0.10", "10.0.0.9", "alpha.example"} {
		if _, err := c.CreateAccount(ctx, "root", h, 22, "", "ssh", secret); err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
	}
	accs, err := c.ListAccounts(ctx)
	if err != nil || len(accs) != 3 {
		t.Fatalf("ListAccounts: %v err=%v", accs, err)
	}
	want := []string{"10.0.0.9", "10.0.0.10", "alpha.example"}
	for i, w := range want {
		if accs[i].Host != w {
			t.Fatalf("account %d = %q, want %q", i, accs[i].Host, w)
		}
	}
}

// TestDeleteRemovesLinks checks that deleting a key or an account also removes
// its links, since SQLite does not enforce the ON DELETE CASCADE by itself.
func TestDeleteRemovesLinks(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.delete_links")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	acc, err := c.CreateAccount(ctx, "root", "example.com", 22, "", "ssh", map[string]string{
		"private_key": testPrivateKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	key1, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM7MFQfcHd1ylZUcKQiI8JWtuQRNG3PWlubfBl1oO9T8 alice", "alice", "", time.Time{})
	if err != nil {
		t.Fatalf("CreatePublicKey: %v", err)
	}
	key2, err := c.CreatePublicKey(ctx, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGt5xX5qCVI5KCwEgY6WES8/A6QAG6l6VkwjhSo/HqX8 bob", "bob", "", time.Time{})
	if err != nil {
		t.Fatalf("CreatePublicKey: %v", err)
	}
	for _, key := range []client.PublicKey{key1, key2} {
		if _, err := c.CreateLink(ctx, acc.Id, key.Id, time.Time{}); err != nil {
			t.Fatalf("CreateLink: %v", err)
		}
	}

	if err := c.DeletePublicKeys(ctx, key1.Id); err != nil {
		t.Fatalf("DeletePublicKeys: %v", err)
	}
	links, err := c.ListLinksForAccount(ctx, acc.Id, true)
	if err != nil || len(links) != 1 || links[0].PublicKeyId != key2.Id {
		t.Fatalf("link to deleted key should be gone: %+v err=%v", links, err)
	}

	if err := c.DeleteAccounts(ctx, acc.Id); err != nil {
		t.Fatalf("DeleteAccounts: %v", err)
	}
	links, err = c.ListLinksForPublicKey(ctx, key2.Id, true)
	if err != nil || len(links) != 0 {
		t.Fatalf("link to deleted account should be gone: %+v err=%v", links, err)
	}
}

// TestDecommissionAccount checks that a successful retreat deletes the account,
// a failed one keeps it unless forced, and both outcomes are audited.
func TestOnboarding(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.onboarding")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	inspect := func(host string, creds *client.BootstrapCredentials) (client.HostInspection, error) {
		progress := make(chan client.ProgressAccount, 16)
		defer close(progress)
		go func() {
			for range progress {
			}
		}()
		return c.InspectHost(ctx, nil, progress, "mock", host, 22, "root", creds)
	}
	finish := func(id client.OnboardingId, selected []int) (client.Account, error) {
		progress := make(chan client.ProgressAccount, 16)
		defer close(progress)
		go func() {
			for range progress {
			}
		}()
		return c.OnboardAccount(ctx, progress, id, "", nil, selected)
	}

	// no credentials: nothing is opened
	if _, err := inspect("a.example.com", nil); err == nil {
		t.Fatal("inspect without credentials should fail")
	}

	// credentials are wiped even though they never leave memory
	password := []byte("hunter2")
	inspection, err := inspect("a.example.com", &client.BootstrapCredentials{Password: password})
	if err != nil {
		t.Fatalf("InspectHost: %v", err)
	}
	if string(password) == "hunter2" {
		t.Fatal("password was not wiped")
	}
	if len(inspection.Keys) != 2 || len(inspection.Skipped) != 1 {
		t.Fatalf("unexpected inspection: %+v", inspection)
	}

	// importing only the second key
	acc, err := finish(inspection.Id, []int{1, 1})
	if err != nil {
		t.Fatalf("OnboardAccount: %v", err)
	}
	keys, err := c.ListPublicKeysLinkedToAccount(ctx, acc.Id, false)
	if err != nil || len(keys) != 1 || keys[0].Comment != "bob@mock" {
		t.Fatalf("expected only bob linked: %v %+v", err, keys)
	}
	if dirty, err := c.IsAccountDirty(ctx, acc); err != nil || dirty {
		t.Fatalf("onboarded account should be clean: dirty=%v err=%v", dirty, err)
	}

	// the session is single use
	if _, err := finish(inspection.Id, nil); err == nil {
		t.Fatal("finishing twice should fail")
	}

	// the same host cannot be added twice
	if _, err := inspect("a.example.com", &client.BootstrapCredentials{UseAgent: true}); err == nil {
		t.Fatal("duplicate account should be rejected")
	}

	// reusing a stored key instead of duplicating it, and cancelling
	second, err := inspect("b.example.com", &client.BootstrapCredentials{UseAgent: true})
	if err != nil {
		t.Fatalf("InspectHost: %v", err)
	}
	acc2, err := finish(second.Id, []int{0, 1})
	if err != nil {
		t.Fatalf("OnboardAccount: %v", err)
	}
	if all, _ := c.ListPublicKeys(ctx); len(all) != 2 {
		t.Fatalf("keys should be reused, got %d", len(all))
	}
	if linked, _ := c.ListPublicKeysLinkedToAccount(ctx, acc2.Id, false); len(linked) != 2 {
		t.Fatalf("expected two linked keys, got %d", len(linked))
	}

	third, err := inspect("c.example.com", &client.BootstrapCredentials{UseAgent: true})
	if err != nil {
		t.Fatalf("InspectHost: %v", err)
	}
	c.CancelOnboarding(third.Id)
	if _, err := finish(third.Id, nil); err == nil {
		t.Fatal("cancelled session should be gone")
	}
}

func TestDecommissionAccount(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.decommission")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}

	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	n := 0
	decommission := func(succeed string, force bool) (client.AccountId, error) {
		n++
		acc, err := c.CreateAccount(ctx, "root", fmt.Sprintf("host%d.example.com", n), 22, "", "mock", map[string]string{"succeed": succeed})
		if err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
		progress := make(chan client.DecommissionProgressAccount, 16)
		err = c.DecommissionAccount(ctx, nil, progress, acc.Id, force)
		close(progress)
		return acc.Id, err
	}
	exists := func(id client.AccountId) bool {
		_, err := c.GetAccount(ctx, id)
		return err == nil
	}

	if id, err := decommission("true", false); err != nil || exists(id) {
		t.Fatalf("success should delete the account: err=%v exists=%v", err, exists(id))
	}
	if id, err := decommission("false", false); err == nil || !exists(id) {
		t.Fatalf("failure without force should keep the account: err=%v exists=%v", err, exists(id))
	}
	if id, err := decommission("false", true); err != nil || exists(id) {
		t.Fatalf("failure with force should delete the account: err=%v exists=%v", err, exists(id))
	}
}

func TestListAccountsDirtyBatchesQueries(t *testing.T) {
	ctx := context.Background()
	c, rec := newLinkClient(t, 33, 15)
	past := time.Now().Add(-time.Hour)
	for _, query := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE accounts SET connector_secret = ?`, []any{`{"succeed":true}`}},
		{`UPDATE accounts SET is_active = ? WHERE id = ?`, []any{false, 4}},
		{`UPDATE accounts SET connector_cache = ? WHERE id = ?`, []any{"invalid", 3}},
		{`INSERT INTO rules (public_key_id, public_key_tag, account_tag) VALUES (1, '', ''), (3, '', '')`, nil},
		{`UPDATE public_keys SET expires_at = ? WHERE id IN (3, 4)`, []any{past}},
	} {
		if _, err := c.bun.ExecContext(ctx, query.sql, query.args...); err != nil {
			t.Fatal(err)
		}
	}
	links := []db.LinkModel{
		{AccountId: 1, PublicKeyId: 1},
		{AccountId: 1, PublicKeyId: 4},
		{AccountId: 1, PublicKeyId: 8},
		{AccountId: 1, PublicKeyId: 5},
		{AccountId: 1, PublicKeyId: 6, ExpiresAt: sql.NullTime{Time: past, Valid: true}},
		{AccountId: 2, PublicKeyId: 9},
		{AccountId: 2, PublicKeyId: 7},
	}
	if _, err := c.bun.NewInsert().Model(&links).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	con, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []client.AccountId{1, 2} {
		account, err := c.GetAccount(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		data, err := c.accountDeployData(ctx, con, account)
		if err != nil {
			t.Fatal(err)
		}
		cache, err := con.Deploy(ctx, data, connector.ConnectionData{}, nil, make(chan connector.Progress, 4))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := cache.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.bun.ExecContext(ctx, "UPDATE accounts SET connector_cache = ? WHERE id = ?", raw, int(id)); err != nil {
			t.Fatal(err)
		}
	}

	rec.take()
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var expected []client.AccountId
	for _, account := range accounts {
		if account.IsActive {
			dirty, err := c.IsAccountDirty(ctx, account)
			if dirty || err != nil {
				expected = append(expected, account.Id)
			}
		}
	}
	if len(expected) != 30 {
		t.Fatalf("expected 30 dirty accounts, got %v", expected)
	}
	individualQueries := rec.take()
	dirty, err := c.ListAccountsDirty(ctx)
	if err != nil {
		t.Fatal(err)
	}
	queries := rec.take()
	var got []client.AccountId
	for _, account := range dirty {
		got = append(got, account.Id)
	}
	if !slices.Equal(got, expected) {
		t.Fatalf("batched dirty accounts = %v, individual checks = %v", got, expected)
	}
	// seven queries in one transaction
	if len(queries) != 9 {
		t.Fatalf("33 accounts required %d queries, want 9:\n%v", len(queries), queries)
	}
	t.Logf("individual checks: %d queries; batched: %d", len(individualQueries), len(queries))
}

func TestListAccountsDirtyReturnsBatchQueryError(t *testing.T) {
	c, _ := newLinkClient(t, 1, 0)
	if _, err := c.bun.NewDropTable().Model((*db.LinkModel)(nil)).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListAccountsDirty(context.Background()); err == nil {
		t.Fatal("expected a batch query error")
	}
}

func TestListAccountsDirtySkipsInactiveAccounts(t *testing.T) {
	ctx := context.Background()
	c, rec := newLinkClient(t, 3, 0)
	if _, err := c.bun.ExecContext(ctx, "UPDATE accounts SET is_active = ?", false); err != nil {
		t.Fatal(err)
	}
	rec.take()
	dirty, err := c.ListAccountsDirty(ctx)
	if err != nil || len(dirty) != 0 {
		t.Fatalf("inactive accounts: %v, %v", dirty, err)
	}
	// accounts and their tags, in one transaction
	if queries := rec.take(); len(queries) != 4 {
		t.Fatalf("inactive accounts required %d queries, want 4", len(queries))
	}
}
