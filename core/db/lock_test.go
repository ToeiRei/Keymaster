// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"
)

func openLocked(t *testing.T, path string) func(context.Context) error {
	t.Helper()
	_, _, closeDB, err := Open(context.Background(), "sqlite", path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return closeDB
}

// shortTTL returns a migrated database whose next Open runs with a lock TTL of
// ttl. Migrating takes long under the race detector, longer than a short
// TTL's 2/3 the first keep-alive must succeed within; the database is
// migrated with the normal TTL first, so the short one only covers the test.
func shortTTL(t *testing.T, ttl time.Duration) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	if err := openLocked(t, path)(context.Background()); err != nil {
		t.Fatalf("close after migrating: %v", err)
	}
	// no keep-alive runs now: release waited for it to end
	old := lockTTL
	lockTTL = ttl
	t.Cleanup(func() { lockTTL = old })
	return path
}

func TestLock_SecondOpenFailsUntilClose(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "keymaster.db")
	closeDB := openLocked(t, path)

	if _, _, _, err := Open(ctx, "sqlite", path); !errors.Is(err, ErrLocked) {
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
	path := shortTTL(t, 2*time.Second)
	ctx := context.Background()
	bunDB, _, closeDB, err := Open(ctx, "sqlite", path)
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
	path := shortTTL(t, 2*time.Second)
	ctx := context.Background()
	bunDB, _, closeDB, err := Open(ctx, "sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bunDB.NewUpdate().Table(lockTable).Set("owner = ?", "other").Where("id = 1").Exec(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(lockTTL)
	if err := closeDB(ctx); !errors.Is(err, ErrLockLost) {
		t.Fatalf("close: got %v, want ErrLockLost", err)
	}
}

// openWithTable opens the database at path, or a new one for "", with a
// table t to write to.
func openWithTable(t *testing.T, path string) (*bun.DB, context.Context, func(context.Context) error) {
	t.Helper()
	ctx := context.Background()
	if path == "" {
		path = filepath.Join(t.TempDir(), "keymaster.db")
	}
	bunDB, lock, closeDB, err := Open(ctx, "sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bunDB.ExecContext(ctx, "CREATE TABLE t (x INTEGER)"); err != nil {
		t.Fatal(err)
	}
	return bunDB, lock, closeDB
}

// takeOver hands the lock to another owner, past the hook.
func takeOver(t *testing.T, bunDB *bun.DB) {
	t.Helper()
	if _, err := bunDB.DB.Exec("UPDATE keymaster_lock SET owner = 'other' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
}

func waitLost(t *testing.T, lock context.Context) {
	t.Helper()
	select {
	case <-lock.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("lock was not lost")
	}
}

func TestLock_LostLockStopsWrites(t *testing.T) {
	path := shortTTL(t, 2*time.Second)
	ctx := context.Background()
	bunDB, lock, closeDB := openWithTable(t, path)
	takeOver(t, bunDB)
	waitLost(t, lock)

	_, err := bunDB.ExecContext(ctx, "INSERT INTO t VALUES (1)")
	if !errors.Is(err, ErrLockLost) || !strings.Contains(err.Error(), "taken over") {
		t.Fatalf("insert: got %v, want ErrLockLost taken over", err)
	}
	if _, err := bunDB.NewSelect().Table("t").Count(ctx); !errors.Is(err, ErrLockLost) {
		t.Fatalf("count: got %v, want ErrLockLost", err)
	}
	if err := closeDB(ctx); !errors.Is(err, ErrLockLost) {
		t.Fatalf("close: got %v, want ErrLockLost", err)
	}
}

func TestLock_LostLockRollsBackTx(t *testing.T) {
	path := shortTTL(t, 2*time.Second)
	ctx := context.Background()
	bunDB, lock, closeDB := openWithTable(t, path)
	defer func() { _ = closeDB(ctx) }()

	err := bunDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)"); err != nil {
			return err
		}
		takeOver(t, bunDB)
		waitLost(t, ctx)
		if _, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (2)"); !errors.Is(err, ErrLockLost) {
			t.Errorf("insert after loss: got %v, want ErrLockLost", err)
		}
		return nil
	})
	if err := TxErr(lock, err); !errors.Is(err, ErrLockLost) {
		t.Fatalf("commit after loss: got %v, want ErrLockLost", err)
	}
	var n int
	if err := bunDB.DB.QueryRow("SELECT COUNT(*) FROM t").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows after rollback: %d, %v", n, err)
	}
}

func TestLock_UnextendableLockExpires(t *testing.T) {
	path := shortTTL(t, 2*time.Second)
	ctx := context.Background()
	bunDB, lock, closeDB := openWithTable(t, path)
	if _, err := bunDB.DB.Exec("DROP TABLE keymaster_lock"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	waitLost(t, lock)
	if d := time.Since(start); d > lockTTL {
		t.Errorf("lost after %s, want before the TTL %s", d, lockTTL)
	}
	_, err := bunDB.ExecContext(ctx, "INSERT INTO t VALUES (1)")
	if !errors.Is(err, ErrLockLost) || !strings.Contains(err.Error(), "not extended") {
		t.Fatalf("insert: got %v, want ErrLockLost not extended", err)
	}
	if err := closeDB(ctx); !errors.Is(err, ErrLockLost) {
		t.Fatalf("close: got %v, want ErrLockLost", err)
	}
}

func setTxGrace(t *testing.T, grace time.Duration) {
	old := txGrace
	txGrace = grace
	t.Cleanup(func() { txGrace = old })
}

func TestLock_ReleaseWaitsForTx(t *testing.T) {
	ctx := context.Background()
	bunDB, _, closeDB := openWithTable(t, "")
	began := make(chan struct{})
	txErr := make(chan error, 1)
	go func() {
		txErr <- bunDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
			close(began)
			time.Sleep(300 * time.Millisecond)
			_, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)")
			return err
		})
	}()
	<-began
	if err := closeDB(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}
	select {
	case err := <-txErr:
		if err != nil {
			t.Fatalf("tx open while closing: %v", err)
		}
	default:
		t.Fatal("close returned before the open tx ended")
	}
}

func TestLock_NoTxAfterClosing(t *testing.T) {
	ctx := context.Background()
	bunDB, _, closeDB := openWithTable(t, "")
	began, end := make(chan struct{}), make(chan struct{})
	txErr := make(chan error, 1)
	go func() {
		txErr <- bunDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
			close(began)
			<-end
			return nil
		})
	}()
	<-began
	closeErr := make(chan error, 1)
	go func() { closeErr <- closeDB(ctx) }()

	for deadline := time.Now().Add(5 * time.Second); ; {
		// read-only: an immediate one would wait for the open tx's write lock
		err := bunDB.RunInTx(ctx, &sql.TxOptions{ReadOnly: true}, func(context.Context, bun.Tx) error { return nil })
		if errors.Is(err, errClosing) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("new tx while closing: got %v, want errClosing", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := bunDB.ExecContext(ctx, "INSERT INTO t VALUES (1)"); !errors.Is(err, errClosing) {
		t.Fatalf("statement while closing: got %v, want errClosing", err)
	}
	close(end)
	if err := <-txErr; err != nil {
		t.Fatalf("open tx: %v", err)
	}
	if err := <-closeErr; err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestLock_ReleaseGraceRollsBack(t *testing.T) {
	setTxGrace(t, 300*time.Millisecond)
	ctx := context.Background()
	bunDB, lock, closeDB := openWithTable(t, "")
	err := bunDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		start := time.Now()
		if err := closeDB(context.Background()); err != nil {
			t.Errorf("close: %v", err)
		}
		if d := time.Since(start); d < txGrace {
			t.Errorf("close returned after %s, before the grace of %s", d, txGrace)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)"); !errors.Is(err, errLockReleased) {
			t.Errorf("insert after release: got %v, want errLockReleased", err)
		}
		return nil
	})
	if err := TxErr(lock, err); !errors.Is(err, errLockReleased) {
		t.Fatalf("commit after release: got %v, want errLockReleased", err)
	}
}

func TestLock_CallerCancelDoesNotAbortTx(t *testing.T) {
	bunDB, _, closeDB := openWithTable(t, "")
	defer func() { _ = closeDB(context.Background()) }()
	ctx, cancel := context.WithCancel(context.Background())
	err := bunDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		cancel()
		_, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)")
		return err
	})
	if err != nil {
		t.Fatalf("tx with a cancelled caller: %v", err)
	}
	err = bunDB.RunInTx(ctx, nil, func(context.Context, bun.Tx) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("tx begun cancelled: got %v, want context.Canceled", err)
	}
}

func TestLock_TxBegunInAnothersContextKeepsItAlive(t *testing.T) {
	ctx := context.Background()
	bunDB, _, closeDB := openWithTable(t, "")
	defer func() { _ = closeDB(ctx) }()

	err := bunDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := bunDB.RunInTx(ctx, &sql.TxOptions{ReadOnly: true}, func(ctx context.Context, inner bun.Tx) error {
			_, err := inner.NewSelect().Table("t").Count(ctx)
			return err
		}); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)")
		return err
	})
	if err != nil {
		t.Fatalf("outer tx after an inner one: %v", err)
	}
}

func TestLock_CancelledBeginKeepsOuterTxAlive(t *testing.T) {
	ctx := context.Background()
	bunDB, _, closeDB := openWithTable(t, "")
	defer func() { _ = closeDB(ctx) }()

	err := bunDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if err := bunDB.RunInTx(cancelled, nil, func(context.Context, bun.Tx) error { return nil }); err == nil {
			t.Error("tx begun with a cancelled ctx succeeded")
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)")
		return err
	})
	if err != nil {
		t.Fatalf("outer tx after a cancelled inner begin: %v", err)
	}
}
