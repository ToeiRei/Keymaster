// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

// ErrLocked reports that another client holds the database lock.
var ErrLocked = errors.New("database is in use by another Keymaster instance")

var errLockLost = errors.New("database lock was taken over by another Keymaster instance")

// lockTTL is how long the lock outlives its last keep-alive, so the lock of
// a crashed client frees itself.
var lockTTL = 30 * time.Second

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
		return "CAST(UNIX_TIMESTAMP(NOW(3)) * 1000 AS SIGNED)", nil
	default:
		return "", fmt.Errorf("unsupported database dialect: %s", bunDB.Dialect().Name())
	}
}

// acquireLock takes the database-wide lock or fails with [ErrLocked]. The lock
// is kept alive until release, which deletes it and reports whether it was
// lost in between.
func acquireLock(ctx context.Context, bunDB *bun.DB) (release func(context.Context) error, err error) {
	now, err := dbNowMs(bunDB)
	if err != nil {
		return nil, err
	}
	if _, err := bunDB.NewCreateTable().Model((*lockRow)(nil)).IfNotExists().Exec(ctx); err != nil {
		return nil, fmt.Errorf("creating lock table: %w", err)
	}

	if _, err := bunDB.NewDelete().Table(lockTable).
		Where("expires_at < ?", now).Exec(ctx); err != nil {
		return nil, fmt.Errorf("clearing expired lock: %w", err)
	}
	token := rand.Text()
	// the primary key lets only one insert win
	if _, err := bunDB.NewRaw("INSERT INTO ? (id, owner, expires_at) VALUES (1, ?, ? + ?)",
		bun.Ident(lockTable), token, now, lockTTL.Milliseconds()).Exec(ctx); err != nil {
		var leftMs int64
		if bunDB.NewSelect().Table(lockTable).ColumnExpr("expires_at - ?", now).
			Where("id = 1").Scan(ctx, &leftMs) != nil {
			return nil, fmt.Errorf("taking lock: %w", err)
		}
		left := max(time.Duration(leftMs)*time.Millisecond, 0).Round(time.Second)
		return nil, fmt.Errorf("%w; its lock expires in %s unless it is still running", ErrLocked, left)
	}

	keepCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	lost := make(chan error, 1)
	go func() { lost <- keepLock(keepCtx, bunDB, now, token) }()
	return func(ctx context.Context) error {
		stop()
		// wait for an extension in flight, or it finds the row gone
		lostErr := <-lost
		_, err := bunDB.NewDelete().Table(lockTable).
			Where("id = 1 AND owner = ?", token).Exec(ctx)
		return errors.Join(lostErr, err)
	}, nil
}

// keepLock extends the lock until ctx ends. A failed extension is retried on
// the next tick; a lock owned by someone else is lost for good.
func keepLock(ctx context.Context, bunDB *bun.DB, now bun.Safe, token string) error {
	ticker := time.NewTicker(lockTTL / 3)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		res, err := bunDB.NewUpdate().Table(lockTable).
			Set("expires_at = ? + ?", now, lockTTL.Milliseconds()).
			Where("id = 1 AND owner = ?", token).Exec(ctx)
		if err != nil {
			continue
		}
		if n, err := res.RowsAffected(); err == nil && n == 0 {
			return errLockLost
		}
	}
}
