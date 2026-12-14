// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/migrate"

	"github.com/toeirei/keymaster/v2/client/bunrewrite/db/migrations"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/connector"
)

// TestUpgrade_GlobalKeysKeepDeployRecords seeds a database at the migration
// before tags with global keys, upgrades it and checks the records a deploy
// writes are those the old code wrote (global keys first, then linked keys,
// each by id; a global key's expiry is its own), so no host turns dirty.
func TestUpgrade_GlobalKeysKeepDeployRecords(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")

	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	old := bun.NewDB(conn, sqlitedialect.New())
	before := migrate.NewMigrations()
	for _, m := range migrations.Migrations.Sorted() {
		if m.Name >= "00000000000010" {
			break
		}
		before.Add(m)
	}
	migrator := migrate.NewMigrator(old, before)
	if err := migrator.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(240 * time.Hour).UTC().Truncate(time.Second)
	past := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO accounts (id, username, host, connector, connector_secret) VALUES (1, 'root', 'a.example', 'mock', '{"succeed":true}')`, nil},
		{`INSERT INTO public_keys (id, algorithm, data, comment, is_global, expires_at) VALUES
			(1, 'ssh-ed25519', 'linked', 'linked', false, NULL),
			(2, 'ssh-ed25519', 'global', 'global', true, NULL),
			(3, 'ssh-ed25519', 'expiring', 'global expiring', true, ?),
			(4, 'ssh-ed25519', 'expired', 'global expired', true, ?),
			(5, 'ssh-ed25519', 'unlinked', 'unlinked', false, NULL)`, []any{future, past}},
		{`INSERT INTO links (account_id, public_key_id, expires_at) VALUES (1, 1, ?)`, []any{future}},
	} {
		if _, err := old.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	c, err := NewBunClient(config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: path}}, "test.keymaster.tags.upgrade")
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })

	account, err := c.GetAccount(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	con, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.accountDeployData(ctx, con, account)
	if err != nil {
		t.Fatal(err)
	}
	want := []connector.DeployRecord{
		{Algorithm: "ssh-ed25519", Data: "global", Comment: "global", IsGlobal: true},
		{Algorithm: "ssh-ed25519", Data: "expiring", Comment: "global expiring", IsGlobal: true, ExpiresAt: future},
		{Algorithm: "ssh-ed25519", Data: "linked", Comment: "linked", ExpiresAt: future},
	}
	if len(data.Records) != len(want) {
		t.Fatalf("records = %+v, want %+v", data.Records, want)
	}
	for i := range want {
		got := data.Records[i]
		if got.Algorithm != want[i].Algorithm || got.Data != want[i].Data || got.Comment != want[i].Comment ||
			got.IsGlobal != want[i].IsGlobal || !got.ExpiresAt.Equal(want[i].ExpiresAt) {
			t.Errorf("record %d = %+v, want %+v", i, got, want[i])
		}
	}

	keys, err := c.ListPublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := c.ListRules(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		if wantAll := k.Id >= 2 && k.Id <= 4; ruleset.AllAccounts(rules, k, time.Now()) != wantAll {
			t.Errorf("key %d (%s): for all accounts = %v", k.Id, k.Comment, !wantAll)
		}
	}
}
