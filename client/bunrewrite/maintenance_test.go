// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun/migrate"
)

// TestBackupMigrationCompatibility checks the migration registry: exports
// name the newest migration and older known ones still import. Scenarios
// cover the refused snapshots.
func TestBackupMigrationCompatibility(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient("test.keymaster.backup_schema")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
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
	if err := c.ExportData(ctx, &buf, client.ExportOptions{}); err != nil {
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
	if err := c.ImportData(ctx, bytes.NewReader(older), false); err != nil {
		t.Fatalf("import older known migration: %v", err)
	}
}

func TestBackupRejectsChangedLiveDatabase(t *testing.T) {
	ctx := context.Background()
	c, err := NewDefaultBunClient("test.keymaster.backup_live_schema")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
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
	if err := c.ExportData(ctx, &valid, client.ExportOptions{}); err != nil {
		t.Fatalf("ExportData: %v", err)
	}
	if _, err := c.bun.NewInsert().Model(&migrate.Migration{Name: "99999999999999", GroupID: 1}).
		ModelTableExpr("bun_migrations").Exec(ctx); err != nil {
		t.Fatalf("record newer migration: %v", err)
	}
	var output bytes.Buffer
	for name, operation := range map[string]func() error{
		"export":  func() error { return c.ExportData(ctx, &output, client.ExportOptions{}) },
		"restore": func() error { return c.ImportData(ctx, bytes.NewReader(valid.Bytes()), true) },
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
