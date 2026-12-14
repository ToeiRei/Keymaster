// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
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

func TestListAccountsDirtyBatchesQueries(t *testing.T) {
	ctx := context.Background()
	c, rec := newSeededClient(t, 33, 15)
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
	for _, r := range []client.Rule{
		{PublicKeyId: 1, AccountId: 1},
		{PublicKeyId: 4, AccountId: 1},
		{PublicKeyId: 8, AccountId: 1},
		{PublicKeyId: 5, AccountId: 1},
		{PublicKeyId: 6, AccountId: 1, ExpiresAt: past},
		{PublicKeyId: 9, AccountId: 2},
		{PublicKeyId: 7, AccountId: 2},
	} {
		model := clientRuleToModel(r)
		if _, err := c.bun.NewInsert().Model(&model).Exec(ctx); err != nil {
			t.Fatal(err)
		}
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
	// six queries in one transaction
	if len(queries) != 8 {
		t.Fatalf("33 accounts required %d queries, want 8:\n%v", len(queries), queries)
	}
	t.Logf("individual checks: %d queries; batched: %d", len(individualQueries), len(queries))
}

func TestListAccountsDirtyReturnsBatchQueryError(t *testing.T) {
	c, _ := newSeededClient(t, 1, 0)
	if _, err := c.bun.NewDropTable().Model((*db.RuleModel)(nil)).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListAccountsDirty(context.Background()); err == nil {
		t.Fatal("expected a batch query error")
	}
}

func TestListAccountsDirtySkipsInactiveAccounts(t *testing.T) {
	ctx := context.Background()
	c, rec := newSeededClient(t, 3, 0)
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
