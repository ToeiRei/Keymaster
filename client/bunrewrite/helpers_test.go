// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"log"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/uptrace/bun"
)

// statements records every statement bun runs, BEGIN and COMMIT included.
type statements struct {
	mu   sync.Mutex
	list []string
}

func (s *statements) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context { return ctx }

func (s *statements) AfterQuery(_ context.Context, e *bun.QueryEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, e.Query)
}

// take returns the statements so far and starts over.
func (s *statements) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.list
	s.list = nil
	return list
}

// newSeededClient is an in-memory client with accounts 1..accounts and public
// keys 1..keys, and a recorder of its statements.
func newSeededClient(t *testing.T, accounts, keys int) (*Client, *statements) {
	t.Helper()
	ctx := context.Background()
	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.seeded")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })
	as := make([]db.AccountModel, accounts)
	for i := range as {
		as[i] = db.AccountModel{ID: i + 1, Username: "user", Host: "host" + strconv.Itoa(i+1), Port: 22, IsActive: true, Connector: "mock"}
	}
	ks := make([]db.PublicKeyModel, keys)
	for i := range ks {
		ks[i] = db.PublicKeyModel{ID: i + 1, Algorithm: "ssh-ed25519", Data: "AAAA" + strconv.Itoa(i+1), Comment: "key" + strconv.Itoa(i+1)}
	}
	var models []any
	if accounts > 0 {
		models = append(models, &as)
	}
	if keys > 0 {
		models = append(models, &ks)
	}
	for _, model := range models {
		if _, err := c.bun.NewInsert().Model(model).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}
	rec := &statements{}
	c.bun = c.bun.(*bun.DB).WithQueryHook(rec)
	return c, rec
}

// giveKey gives one key to one account by a rule, failing the test on error.
func giveKey(t testing.TB, c client.Client, account client.AccountId, key client.PublicKeyId, expiresAt time.Time) client.Rule {
	t.Helper()
	r, err := c.CreateRule(context.Background(), client.Rule{PublicKeyId: key, AccountId: account, ExpiresAt: expiresAt})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	return r
}

// keyRules returns the rules giving one key to the account, with expired
// ones when expired.
func keyRules(t testing.TB, c client.Client, account client.AccountId, expired bool) []client.Rule {
	t.Helper()
	rules, err := c.ListRules(context.Background(), expired)
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	var out []client.Rule
	for _, r := range rules {
		if r.PublicKeyId != 0 && r.AccountId == account {
			out = append(out, r)
		}
	}
	return out
}
