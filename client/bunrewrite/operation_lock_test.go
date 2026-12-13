// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"bytes"
	"context"
	"errors"
	"log"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/uptrace/bun/migrate"
)

func operationTestClients(t *testing.T) (*Client, *Client, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shared.db")
	cfg := config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: path}}
	first, err := NewBunClient(cfg, log.Default(), "test.first")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := first.Close(context.Background()); err != nil {
			t.Errorf("close first client: %v", err)
		}
	})
	second, err := NewBunClient(cfg, log.Default(), "test.second")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := second.Close(context.Background()); err != nil {
			t.Errorf("close second client: %v", err)
		}
	})
	return first, second, path
}

func TestMaintenanceWaitsForWriter(t *testing.T) {
	first, second, path := operationTestClients(t)
	ctx := context.Background()
	var valid bytes.Buffer
	if err := second.ExportData(ctx, &valid); err != nil {
		t.Fatal(err)
	}
	_, release, err := first.beginOperation(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	released := false
	defer func() {
		if !released {
			if err := release(); err != nil {
				t.Errorf("release writer: %v", err)
			}
		}
	}()

	_, releaseSecond, err := second.beginOperation(ctx, false)
	if err != nil {
		t.Fatalf("concurrent writer: %v", err)
	}
	if err := releaseSecond(); err != nil {
		t.Fatal(err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	var backup bytes.Buffer
	if err := second.ExportData(waitCtx, &backup); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("backup while writer active: %v", err)
	}
	if backup.Len() != 0 {
		t.Fatal("blocked backup wrote data")
	}
	restoreCtx, cancelRestore := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancelRestore()
	if err := second.ImportData(restoreCtx, bytes.NewReader(valid.Bytes()), true); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("restore while writer active: %v", err)
	}

	opened := make(chan error, 1)
	go func() {
		database, err := db.Open("sqlite", path)
		if err == nil {
			err = database.Close()
		}
		opened <- err
	}()
	select {
	case err := <-opened:
		t.Fatalf("startup completed while writer active: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	if err := release(); err != nil {
		t.Fatal(err)
	}
	released = true
	select {
	case err := <-opened:
		if err != nil {
			t.Fatalf("startup after writer released: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("startup did not resume")
	}
	if err := second.ExportData(ctx, &backup); err != nil {
		t.Fatalf("backup after writer released: %v", err)
	}
}

func TestWriterWaitsForMaintenance(t *testing.T) {
	first, second, _ := operationTestClients(t)
	ctx := context.Background()
	_, release, err := first.beginOperation(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	released := false
	defer func() {
		if !released {
			if err := release(); err != nil {
				t.Errorf("release maintenance: %v", err)
			}
		}
	}()

	waitCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	_, err = second.CreateAccount(waitCtx, "root", "example.com", 22, "", "mock", map[string]string{"succeed": "true"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("write while maintenance active: %v", err)
	}
	accounts, err := second.ListAccounts(ctx)
	if err != nil || len(accounts) != 0 {
		t.Fatalf("accounts during maintenance: %v, %v", accounts, err)
	}

	if err := release(); err != nil {
		t.Fatal(err)
	}
	released = true
	if err := second.WithTransaction(ctx, func(ctx context.Context, tx client.Client) error {
		_, err := tx.CreateAccount(ctx, "root", "example.com", 22, "", "mock", map[string]string{"succeed": "true"})
		return err
	}); err != nil {
		t.Fatalf("nested write after maintenance: %v", err)
	}
}

func TestWriterRejectsSchemaChangedAfterStartup(t *testing.T) {
	first, second, _ := operationTestClients(t)
	ctx := context.Background()
	_, release, err := first.beginOperation(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.bun.NewInsert().Model(&migrate.Migration{Name: "99999999999999", GroupID: 1}).
		ModelTableExpr("bun_migrations").Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	_, err = second.CreateAccount(ctx, "root", "example.com", 22, "", "mock", map[string]string{"succeed": "true"})
	if err == nil || !strings.Contains(err.Error(), "99999999999999") {
		t.Fatalf("write with newer schema: %v", err)
	}
	var writers int
	if err := second.db.NewSelect().Table("keymaster_operation_writers").ColumnExpr("COUNT(*)").Scan(ctx, &writers); err != nil || writers != 0 {
		t.Fatalf("writer registrations after rejected write: %d, %v", writers, err)
	}
}

func TestOperationReleaseAfterCancellation(t *testing.T) {
	first, second, _ := operationTestClients(t)
	ctx, cancel := context.WithCancel(context.Background())
	_, release, err := first.beginOperation(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := release(); err != nil {
		t.Fatalf("release after cancellation: %v", err)
	}
	var backup bytes.Buffer
	if err := second.ExportData(context.Background(), &backup); err != nil {
		t.Fatalf("backup after cancellation: %v", err)
	}
}

func TestMaintenanceInsideWriteTransactionFails(t *testing.T) {
	first, _, _ := operationTestClients(t)
	err := first.WithTransaction(context.Background(), func(ctx context.Context, tx client.Client) error {
		var backup bytes.Buffer
		return tx.ExportData(ctx, &backup)
	})
	if err == nil || !strings.Contains(err.Error(), "maintenance cannot run inside a write operation") {
		t.Fatalf("maintenance inside write transaction: %v", err)
	}
	var backup bytes.Buffer
	if err := first.ExportData(context.Background(), &backup); err != nil {
		t.Fatalf("backup after transaction: %v", err)
	}
}
