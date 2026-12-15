// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// ErrLocked reports that another client holds the database lock.
var ErrLocked = errors.New("database is in use by another Keymaster instance")

// ErrLockLost reports that this client lost the database lock. Every database
// operation fails from then on.
var ErrLockLost = errors.New("database lock lost")

// canceledError is a cause the lock cancels contexts with. It also is
// [context.Canceled], as it is their Err.
type canceledError struct{ error }

func (e canceledError) Unwrap() error        { return e.error }
func (e canceledError) Is(target error) bool { return target == context.Canceled }

var (
	errLockReleased = canceledError{errors.New("database lock released")}
	errClosing      = canceledError{errors.New("database is closing")}
)

// txGrace is how long release waits for open transactions to finish.
var txGrace = 10 * time.Second

// lockTTL is how long the lock outlives its last keep-alive, so the lock of
// a crashed client frees itself.
var lockTTL = 60 * time.Second

const lockTable = "keymaster_lock"

// lockRow only creates the table; the lock is read and written by name.
type lockRow struct {
	bun.BaseModel `bun:"table:keymaster_lock"`

	ID    int    `bun:"id,pk"`
	Owner string `bun:"owner,notnull"`
	// ExpiresAt is in unix milliseconds by the database clock.
	ExpiresAt int64 `bun:"expires_at,notnull"`
}

// dbNowMs is the database clock in unix milliseconds, so clients on hosts
// with skewed clocks agree on when a lock expires.
func dbNowMs(bunDB *bun.DB) (bun.Safe, error) {
	switch bunDB.Dialect().Name() {
	case dialect.SQLite:
		return "CAST((julianday('now') - 2440587.5) * 86400000 AS INTEGER)", nil
	case dialect.PG:
		return "CAST(EXTRACT(EPOCH FROM clock_timestamp()) * 1000 AS BIGINT)", nil
	case dialect.MySQL:
		// UNIX_TIMESTAMP(NOW()) would go through the session time zone
		return "TIMESTAMPDIFF(MICROSECOND, '1970-01-01', UTC_TIMESTAMP(6)) DIV 1000", nil
	default:
		return "", fmt.Errorf("unsupported database dialect: %s", bunDB.Dialect().Name())
	}
}

// acquireLock takes the database-wide lock or fails with [ErrLocked]. It
// returns the hook guarding queries by the lock, and the function releasing
// it. The lock is kept alive until release; the hook's lock is cancelled with
// [ErrLockLost] when it is lost, and when it is released. Release stops new
// transactions, waits up to txGrace for the open ones, deletes the lock and
// reports whether it was lost in between.
func acquireLock(ctx context.Context, bunDB *bun.DB) (lockHook, func(context.Context) error, error) {
	now, err := dbNowMs(bunDB)
	if err != nil {
		return lockHook{}, nil, err
	}
	if _, err := bunDB.NewCreateTable().Model((*lockRow)(nil)).IfNotExists().Exec(ctx); err != nil {
		return lockHook{}, nil, fmt.Errorf("creating lock table: %w", err)
	}

	if _, err := bunDB.NewDelete().Table(lockTable).
		Where("expires_at < ?", now).Exec(ctx); err != nil {
		return lockHook{}, nil, fmt.Errorf("clearing expired lock: %w", err)
	}
	token := rand.Text()
	start := time.Now()
	// the primary key lets only one insert win
	if _, err := bunDB.NewRaw("INSERT INTO ? (id, owner, expires_at) VALUES (1, ?, ? + ?)",
		bun.Ident(lockTable), token, now, lockTTL.Milliseconds()).Exec(ctx); err != nil {
		var leftMs int64
		if bunDB.NewSelect().Table(lockTable).ColumnExpr("expires_at - ?", now).
			Where("id = 1").Scan(ctx, &leftMs) != nil {
			return lockHook{}, nil, fmt.Errorf("taking lock: %w", err)
		}
		left := max(time.Duration(leftMs)*time.Millisecond, 0).Round(time.Second)
		return lockHook{}, nil, fmt.Errorf("%w; its lock expires in %s unless it is still running", ErrLocked, left)
	}

	lock, lose := context.WithCancelCause(context.WithoutCancel(ctx))
	keepCtx, stop := context.WithCancel(lock)
	done := make(chan struct{})
	go func() {
		defer close(done)
		keepLock(keepCtx, lose, bunDB, now, token, start)
	}()
	closing, closeNew := context.WithCancelCause(context.WithoutCancel(ctx))
	txs := &txTracker{idle: make(chan struct{})}
	return lockHook{lock, closing, txs}, func(ctx context.Context) error {
		// let open transactions finish while the lock is still kept alive
		closeNew(errClosing)
		grace := time.NewTimer(txGrace)
		defer grace.Stop()
		select {
		case <-txs.close():
		case <-ctx.Done():
		case <-grace.C:
		}
		stop()
		// wait for an extension in flight, or it finds the row gone
		<-done
		var lostErr error
		if cause := context.Cause(lock); errors.Is(cause, ErrLockLost) {
			lostErr = cause
		}
		// nothing writes once the row is gone
		lose(errLockReleased)
		_, err := bunDB.NewDelete().Table(lockTable).
			Where("id = 1 AND owner = ?", token).Exec(ctx)
		return errors.Join(lostErr, err)
	}, nil
}

// keepLock extends the lock every lockTTL/6 until ctx ends; a failed
// extension is retried on the next tick. It calls lose when the lock is owned
// by someone else, or lockTTL/3 before it may expire, which leaves that long
// for statements in flight. The expiry is measured from before the last
// extension, so it is never later than the database's.
func keepLock(ctx context.Context, lose context.CancelCauseFunc, bunDB *bun.DB, now bun.Safe, token string, start time.Time) {
	stopAfter := lockTTL - lockTTL/3
	stopAt := start.Add(stopAfter)
	// a timer, not AfterFunc: release relies on no lose after keepLock returned
	expire := time.NewTimer(time.Until(stopAt))
	defer expire.Stop()
	ticker := time.NewTicker(lockTTL / 6)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-expire.C:
			lose(canceledError{fmt.Errorf("%w: not extended for %s", ErrLockLost, stopAfter)})
			return
		case <-ticker.C:
		}
		start := time.Now()
		extendCtx, cancel := context.WithDeadline(ctx, stopAt)
		res, err := bunDB.NewUpdate().Table(lockTable).
			Set("expires_at = ? + ?", now, lockTTL.Milliseconds()).
			Where("id = 1 AND owner = ?", token).Exec(extendCtx)
		cancel()
		if err != nil {
			continue
		}
		n, err := res.RowsAffected()
		if err != nil {
			continue
		}
		if n == 0 {
			lose(canceledError{fmt.Errorf("%w: taken over by another Keymaster instance", ErrLockLost)})
			return
		}
		stopAt = start.Add(stopAfter)
		expire.Reset(time.Until(stopAt))
	}
}

// TxErr reports a transaction that failed because lock ended, as Open
// returned it, with the reason: one the lost lock rolled back fails to commit
// with [sql.ErrTxDone].
func TxErr(lock context.Context, err error) error {
	cause := context.Cause(lock)
	if err == nil || cause == nil || errors.Is(err, cause) {
		return err
	}
	if errors.Is(err, sql.ErrTxDone) || errors.Is(err, context.Canceled) {
		return errors.Join(cause, err)
	}
	return err
}

// txTracker counts open transactions until close stops new ones.
type txTracker struct {
	mu     sync.Mutex
	n      int
	closed bool
	idle   chan struct{}
}

func (t *txTracker) begin() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return false
	}
	t.n++
	return true
}

func (t *txTracker) end() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.n--
	if t.closed && t.n == 0 {
		close(t.idle)
	}
}

// close stops new transactions; the channel closes once the open ones ended.
func (t *txTracker) close() <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.closed {
		t.closed = true
		if t.n == 0 {
			close(t.idle)
		}
	}
	return t.idle
}

// lockHook fails every query once the lock is lost, and ties each
// transaction to the lock, so that it rolls back and cannot commit. Once
// closing ends, only open transactions go on.
type lockHook struct {
	lock, closing context.Context
	txs           *txTracker
}

// lockHook implements [bun.QueryHook]
var _ bun.QueryHook = lockHook{}

// lockTxKey holds a guarded transaction's *lockTx in its context.
type lockTxKey struct{}

type lockTx struct {
	lock context.Context
	done func()
}

// lockedCtx reports the cause of its cancellation as its error, so a query
// failed by the lock says why.
type lockedCtx struct{ context.Context }

func (c lockedCtx) Err() error {
	if c.Context.Err() == nil {
		return nil
	}
	return context.Cause(c.Context)
}

func (h lockHook) tx(ctx context.Context) *lockTx {
	if tx, ok := ctx.Value(lockTxKey{}).(*lockTx); ok && tx != nil && tx.lock == h.lock {
		return tx
	}
	return nil
}

func (h lockHook) BeforeQuery(ctx context.Context, event *bun.QueryEvent) context.Context {
	// a transaction begun in another's context still gets its own lockTx
	if event.QueryTemplate != "BEGIN" && h.tx(ctx) != nil {
		return ctx
	}
	if h.lock.Err() != nil {
		return lockedCtx{h.lock}
	}
	if event.QueryTemplate != "BEGIN" {
		if h.closing.Err() != nil {
			return lockedCtx{h.closing}
		}
		return ctx
	}
	if ctx.Err() != nil {
		// hides a transaction ctx may be derived from, whose end is not this one's
		return context.WithValue(ctx, lockTxKey{}, (*lockTx)(nil))
	}
	if !h.txs.begin() {
		return lockedCtx{h.closing}
	}
	// only the lock ends a transaction early: a cancelled caller stops
	// between transactions
	txCtx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	stop := context.AfterFunc(h.lock, func() { cancel(context.Cause(h.lock)) })
	var once sync.Once
	return context.WithValue(lockedCtx{txCtx}, lockTxKey{}, &lockTx{h.lock, func() {
		once.Do(func() {
			stop()
			cancel(nil)
			h.txs.end()
		})
	}})
}

func (h lockHook) AfterQuery(ctx context.Context, event *bun.QueryEvent) {
	switch event.QueryTemplate {
	case "BEGIN":
		if event.Err == nil {
			return
		}
	case "COMMIT", "ROLLBACK":
	default:
		return
	}
	if tx := h.tx(ctx); tx != nil {
		tx.done()
	}
}
