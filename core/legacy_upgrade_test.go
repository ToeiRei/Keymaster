// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"

	_ "modernc.org/sqlite"
)

// seedLegacyDatabase writes an on-disk SQLite file in the original (000001)
// schema, populated the way a real pre-bunrewrite install would be, and
// records that migration so Open() takes the legacy bridge path. It returns the
// system key it seeded: the connector validates a secret when it parses one, so
// reading the migrated account back only works with a real key. Without
// systemKey it seeds none and returns "", like an install that never generated
// one.
func seedLegacyDatabase(t *testing.T, path string, systemKey bool) string {
	t.Helper()

	legacyPrivateKey := testPrivateKeyPEM(t)

	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open seed connection: %v", err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			t.Errorf("close seed connection: %v", err)
		}
	}()

	schema, err := os.ReadFile(filepath.Join("db", "legacymigrate", "migrations", "sqlite", "000001_create_initial_tables.up.sql"))
	if err != nil {
		t.Fatalf("read legacy schema: %v", err)
	}

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMP)`,
		string(schema),
		`INSERT INTO schema_migrations (version, applied_at) VALUES ('000001_create_initial_tables', CURRENT_TIMESTAMP)`,
		`INSERT INTO accounts (id, username, hostname, label, serial, is_active) VALUES (1, 'root', 'example.com', 'production host', 3, 1)`,
		`INSERT INTO public_keys (id, algorithm, key_data, comment, is_global) VALUES (1, 'ssh-ed25519', 'AAAAC3NzaC1lZDI1NTE5alice', 'alice', 0)`,
		`INSERT INTO account_keys (account_id, key_id) VALUES (1, 1)`,
		`INSERT INTO audit_log (id, timestamp, username, action, details) VALUES (1, '2026-01-02 03:04:05+00:00', 'jannes', 'ADD_ACCOUNT', 'account: root@example.com')`,
	}
	if systemKey {
		stmts = append(stmts, `INSERT INTO system_keys (serial, public_key, private_key, is_active) VALUES (3, 'ssh-ed25519 AAAAsystem', '`+legacyPrivateKey+`', 1)`)
	} else {
		legacyPrivateKey = ""
	}
	for _, stmt := range stmts {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatalf("seed %.40q: %v", stmt, err)
		}
	}
	return legacyPrivateKey
}

// TestLegacyUpgrade_ReadableThroughClient is the end-to-end counterpart to the
// migration tests: it opens the real client against a legacy on-disk database
// and reads it back through the public API, which is where a missed data
// migration actually shows up (an unresolvable connector, a missing deploy
// secret, or audit details that no longer unmarshal).
func TestLegacyUpgrade_ReadableThroughClient(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	legacyPrivateKey := seedLegacyDatabase(t, path, true)

	cfg := config.Config{
		Database: config.ConfigDatabase{Type: "sqlite", Dsn: path},
		Language: "de",
	}
	c, err := Open(cfg, "test.keymaster.legacy_upgrade")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accounts))
	}
	acc := accounts[0]
	if acc.Username != "root" || acc.Host != "example.com" || acc.Port != 22 {
		t.Fatalf("account not reshaped: %+v", acc)
	}
	if acc.Description != "production host" {
		t.Fatalf("legacy label not preserved in description: %q", acc.Description)
	}
	if acc.Connector != "ssh" {
		t.Fatalf("connector %q would not resolve", acc.Connector)
	}
	// connector_secret holds the ssh connector's JSON shape, so read the key
	// back through the connector rather than comparing the raw column.
	stored, err := c.accountConnectorState(ctx, acc.Id)
	if err != nil {
		t.Fatal(err)
	}
	con, err := connector.Resolve(acc.Connector)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := con.ParseSecret(stored.ConnectorSecret)
	if err != nil {
		t.Fatal(err)
	}
	secretFields := secret.Fields()
	if len(secretFields) == 0 || secretFields[0].Key != "private_key" {
		t.Fatalf("unexpected secret fields: %+v", secretFields)
	}
	if secretFields[0].Value != legacyPrivateKey {
		t.Fatalf("system private key not carried into connector_secret: %q", secretFields[0].Value)
	}
	if acc.Serial != 3 {
		t.Fatalf("serial not preserved: %d", acc.Serial)
	}

	keys, err := c.ListAccountKeys(ctx, acc.Id, false)
	if err != nil {
		t.Fatalf("ListAccountKeys: %v", err)
	}
	if len(keys) != 1 || keys[0].Comment != "alice" {
		t.Fatalf("account_keys not carried into rules: %+v", keys)
	}

	logs, err := c.ListAuditLogs(ctx, 0, 0)
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}
	var legacyEntry *api.AuditLog
	for i, entry := range logs {
		if entry.Action == "ADD_ACCOUNT" {
			legacyEntry = &logs[i]
			break
		}
	}
	if legacyEntry == nil {
		t.Fatalf("legacy audit entry missing from %+v", logs)
	}
	if got, want := legacyEntry.Details.String(), `legacy="account: root@example.com"`; got != want {
		t.Fatalf("legacy audit details = %q, want %q", got, want)
	}
	if legacyEntry.Timestamp.IsZero() {
		t.Error("legacy audit timestamp did not survive")
	}
}

// TestLegacyUpgrade_AUserOnAnotherPort checks that the legacy key on user and
// host is gone after the upgrade, and the new one on user, host and port holds.
func TestLegacyUpgrade_AUserOnAnotherPort(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	legacyPrivateKey := seedLegacyDatabase(t, path, true)

	cfg := config.Config{
		Database: config.ConfigDatabase{Type: "sqlite", Dsn: path},
		Language: "en",
	}
	c, err := Open(cfg, "test.keymaster.legacy_upgrade")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	secret := map[string]string{"private_key": legacyPrivateKey}
	if _, err := c.CreateAccount(ctx, "root", "example.com", 2222, "", "ssh", secret); err != nil {
		t.Fatalf("root@example.com:2222 next to the legacy account: %v", err)
	}
	_, err = c.CreateAccount(ctx, "root", "example.com", 22, "", "ssh", secret)
	if le, ok := errors.AsType[*i18n.LocalizedError](err); !ok || le.MessageID() != "errors.client.account_exists" {
		t.Fatalf("a second root@example.com:22: want account_exists, got %v", err)
	}
}

// TestLegacyUpgrade_WithoutSystemKeyStaysReadable covers #173: an account
// without a secret is listed; only what needs the secret fails, saying why.
func TestLegacyUpgrade_WithoutSystemKeyStaysReadable(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	seedLegacyDatabase(t, path, false)

	cfg := config.Config{
		Database: config.ConfigDatabase{Type: "sqlite", Dsn: path},
		Language: "en",
	}
	c, err := Open(cfg, "test.keymaster.legacy_upgrade")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	if len(accounts) != 1 || accounts[0].ConnectorSecret != nil {
		t.Fatalf("want the account without a secret, got %+v", accounts)
	}
	acc := accounts[0]
	if _, err := c.GetAccount(ctx, acc.Id); err != nil {
		t.Fatalf("GetAccount: %v", err)
	}

	dirty, err := c.ListAccountsDirty(ctx)
	if err != nil {
		t.Fatalf("ListAccountsDirty: %v", err)
	}
	if len(dirty) != 1 || dirty[0].Id != acc.Id {
		t.Fatalf("an account that cannot be deployed is not up to date, got %+v", dirty)
	}

	_, err = c.IsAccountDirty(ctx, acc.Id)
	if le, ok := errors.AsType[*i18n.LocalizedError](err); !ok || le.MessageID() != "errors.connector.missing_secret" {
		t.Fatalf("IsAccountDirty: want missing_secret, got %v", err)
	}
}

// TestLegacyUpgrade_DSNWithForeignKeys opens a legacy database with a DSN
// that turns foreign keys on. The legacy migrations rebuild public_keys and
// accounts, which with foreign keys on would delete their assignments, so they
// must run without them whatever the DSN says.
func TestLegacyUpgrade_DSNWithForeignKeys(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	seedLegacyDatabase(t, path, true)

	cfg := config.Config{
		Database: config.ConfigDatabase{Type: "sqlite", Dsn: path + "?_foreign_keys=1"},
		Language: "de",
	}
	c, err := Open(cfg, "test.keymaster.legacy_upgrade")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	accounts, err := c.ListAccounts(ctx)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("ListAccounts = %+v, %v; want the legacy account", accounts, err)
	}
	keys, err := c.ListAccountKeys(ctx, accounts[0].Id, false)
	if err != nil {
		t.Fatalf("ListAccountKeys: %v", err)
	}
	if len(keys) != 1 || keys[0].Comment != "alice" {
		t.Fatalf("assignment lost in the upgrade: %+v", keys)
	}
}

// TestAnUnparsableSecretStaysReadable: a stored secret that is not empty but
// does not parse is listed like a missing one, and says it does not parse.
func TestAnUnparsableSecretStaysReadable(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	seedLegacyDatabase(t, path, true)
	cfg := config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: path}, Language: "en"}
	c, err := Open(cfg, "test.keymaster.legacy_upgrade")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := c.Close(ctx); err != nil {
		t.Fatalf("close client: %v", err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE accounts SET connector_secret = '{'`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	c, err = Open(cfg, "test.keymaster.legacy_upgrade")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()
	accounts, err := c.ListAccounts(ctx)
	if err != nil || len(accounts) != 1 || accounts[0].ConnectorSecret != nil {
		t.Fatalf("want the account without a secret, got %+v, %v", accounts, err)
	}
	_, err = c.IsAccountDirty(ctx, accounts[0].Id)
	if le, ok := errors.AsType[*i18n.LocalizedError](err); !ok || le.MessageID() != "errors.connector.parse_secret" {
		t.Fatalf("IsAccountDirty: want parse_secret, got %v", err)
	}
}
