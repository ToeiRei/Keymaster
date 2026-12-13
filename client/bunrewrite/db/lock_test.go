// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openLocked(t *testing.T, path string) func(context.Context) error {
	t.Helper()
	_, closeDB, err := Open(context.Background(), "sqlite", path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return closeDB
}

func setLockTTL(t *testing.T, ttl time.Duration) {
	old := lockTTL
	lockTTL = ttl
	t.Cleanup(func() { lockTTL = old })
}

func TestLock_SecondOpenFailsUntilClose(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	closeDB := openLocked(t, path)

	if _, _, err := Open(ctx, "sqlite", path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second Open: got %v, want ErrLocked", err)
	}
	if err := closeDB(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := openLocked(t, path)(ctx); err != nil {
		t.Fatalf("close reopened: %v", err)
	}
}

func TestLock_ExpiredLockIsTakenOver(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	crashed := newBunDB(conn)
	if _, err := crashed.NewCreateTable().Model((*lockRow)(nil)).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := crashed.NewInsert().Model(&lockRow{ID: 1, Owner: "crashed", ExpiresAt: time.Now().Add(-time.Second).UnixMilli()}).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if err := crashed.Close(); err != nil {
		t.Fatal(err)
	}

	if err := openLocked(t, path)(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestLock_KeepAliveExtends(t *testing.T) {
	setLockTTL(t, 2*time.Second)
	ctx := context.Background()
	bunDB, closeDB, err := Open(ctx, "sqlite", filepath.Join(t.TempDir(), "keymaster.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closeDB(ctx) }()

	expiresAt := func() int64 {
		var at int64
		if err := bunDB.NewSelect().Table(lockTable).Column("expires_at").Where("id = 1").Scan(ctx, &at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	first := expiresAt()
	for deadline := time.Now().Add(5 * time.Second); expiresAt() <= first; {
		if time.Now().After(deadline) {
			t.Fatal("lock was not extended")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestLock_ReleaseReportsLostLock(t *testing.T) {
	setLockTTL(t, 300*time.Millisecond)
	ctx := context.Background()
	bunDB, closeDB, err := Open(ctx, "sqlite", filepath.Join(t.TempDir(), "keymaster.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bunDB.NewUpdate().Table(lockTable).Set("owner = ?", "other").Where("id = 1").Exec(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(lockTTL)
	if err := closeDB(ctx); !errors.Is(err, errLockLost) {
		t.Fatalf("close: got %v, want errLockLost", err)
	}
}
