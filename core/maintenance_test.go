// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun/migrate"
)

// TestBackupMigrationCompatibility checks the migration registry: exports
// name the newest migration and older known ones still import. Scenarios
// cover the refused snapshots.
func TestBackupMigrationCompatibility(t *testing.T) {
	ctx := context.Background()
	c, err := OpenMemory("test.keymaster.backup_schema")
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()
	if _, err := c.CreateAccount(ctx, "root", "example.com", 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	var buf bytes.Buffer
	if err := c.ExportData(ctx, &buf, api.ExportOptions{}); err != nil {
		t.Fatalf("ExportData: %v", err)
	}
	var exported snapshot
	if err := json.Unmarshal(buf.Bytes(), &exported); err != nil {
		t.Fatalf("decode backup: %v", err)
	}
	registered := registeredBackupMigrations()
	if exported.Migration != registered[len(registered)-1] {
		t.Fatalf("exported migration = %q", exported.Migration)
	}

	exported.Migration = registered[0]
	older, err := json.Marshal(exported)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ImportData(ctx, bytes.NewReader(older)); err != nil {
		t.Fatalf("import older known migration: %v", err)
	}
}

func TestBackupRejectsChangedLiveDatabase(t *testing.T) {
	ctx := context.Background()
	c, err := OpenMemory("test.keymaster.backup_live_schema")
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer func() {
		if err := c.Close(ctx); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()
	if _, err := c.CreateAccount(ctx, "root", "example.com", 22, "", "mock", map[string]string{"succeed": "true"}); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	var valid bytes.Buffer
	if err := c.ExportData(ctx, &valid, api.ExportOptions{}); err != nil {
		t.Fatalf("ExportData: %v", err)
	}
	if _, err := c.bun.NewInsert().Model(&migrate.Migration{Name: "99999999999999", GroupID: 1}).
		ModelTableExpr("bun_migrations").Exec(ctx); err != nil {
		t.Fatalf("record newer migration: %v", err)
	}
	var output bytes.Buffer
	for name, operation := range map[string]func() error{
		"export":  func() error { return c.ExportData(ctx, &output, api.ExportOptions{}) },
		"restore": func() error { return c.ImportData(ctx, bytes.NewReader(valid.Bytes())) },
	} {
		t.Run(name, func(t *testing.T) {
			err := operation()
			var localized *i18n.LocalizedError
			if !errors.As(err, &localized) || localized.MessageID() != "errors.client.backup_database_schema" {
				t.Fatalf("error = %v, want database schema incompatibility", err)
			}
		})
	}
	if output.Len() != 0 {
		t.Fatal("export wrote data despite incompatible database schema")
	}
	accounts, err := c.ListAccounts(ctx)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("accounts after rejected restore = %v, err = %v", accounts, err)
	}
}

// A failure saving the new secret must restore the old key using the evidence
// from the rotated file, then remember what the rollback wrote.
func TestRotationRollbackUsesCurrentHostCache(t *testing.T) {
	ctx := t.Context()
	c, err := OpenMemory("test.keymaster.rotate_rollback_cache")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(context.Background()) }()
	account, err := c.CreateAccount(ctx, "ops", "nas.example.org", 22, "", "mock", map[string]string{"succeed": "true"})
	if err != nil {
		t.Fatal(err)
	}
	base, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.accountDeployData(ctx, base, account)
	if err != nil {
		t.Fatal(err)
	}
	// Reject only updates to the new secret. The old account remains available
	// for recording the successful rollback without changing its key.
	_, err = c.bun.ExecContext(ctx, `CREATE TRIGGER reject_rotated_secret BEFORE UPDATE OF connector_secret ON accounts
		BEGIN SELECT RAISE(ABORT, 'cannot store rotated secret'); END`)
	if err != nil {
		t.Fatal(err)
	}
	con := &rotationRollbackConnector{Connector: base, rotated: &rotationTestCache{"rotated file"}, restored: &rotationTestCache{"restored file"}}
	err = c.rotateAndStore(ctx, con, account, "", nil, make(chan api.ProgressAccount, 16))
	var localized *i18n.LocalizedError
	if !errors.As(err, &localized) || localized.MessageID() != "errors.client.rotate_store" {
		t.Fatalf("rotation = %v, want failed secret storage", err)
	}
	if con.rollbackData == nil || con.rollbackData.Cache != con.rotated || con.rollbackData.SystemKeySerial != data.SystemKeySerial {
		t.Fatalf("rollback data = %+v; want rotated cache and original serial", con.rollbackData)
	}
	old, err := data.Secret.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	used, err := con.rollbackData.Secret.Serialize()
	if err != nil || used != old {
		t.Fatal("rollback did not use the original secret")
	}
	stored := db.AccountModel{ID: int(account.Id)}
	if err := c.bun.NewSelect().Model(&stored).WherePK().Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if stored.ConnectorCache != con.restored.value || stored.Serial != data.SystemKeySerial || stored.ConnectorSecret != old {
		t.Fatal("database did not keep the old secret and serial with the restored cache")
	}
}

type rotationTestCache struct{ value string }

func (c *rotationTestCache) Serialize() (string, error) { return c.value, nil }

type rotationRollbackConnector struct {
	connector.Connector
	rotated, restored *rotationTestCache
	rollbackData      *connector.DeployData
}

func (c *rotationRollbackConnector) RotateKey(_ context.Context, data connector.DeployData, _ connector.ConnectionData, _ string, _ connector.UserRequester, _ chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	return data.Secret, c.rotated, nil
}

func (c *rotationRollbackConnector) Deploy(_ context.Context, data connector.DeployData, _ connector.ConnectionData, _ connector.UserRequester, _ chan<- connector.Progress) (connector.Cache, error) {
	c.rollbackData = &data
	return c.restored, nil
}
