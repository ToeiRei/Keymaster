// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
)

type operationContextKey struct{}

type activeOperation struct {
	lock      *db.OperationLock
	exclusive bool
	active    atomic.Bool
}

func (c *Client) beginOperation(ctx context.Context, exclusive bool) (context.Context, func() error, error) {
	if active, ok := ctx.Value(operationContextKey{}).(*activeOperation); ok && active.lock == c.operations {
		if !active.active.Load() {
			return ctx, nil, errors.New("operation context has already been released")
		}
		if exclusive && !active.exclusive {
			return ctx, nil, errors.New("maintenance cannot run inside a write operation")
		}
		return ctx, func() error { return nil }, nil
	}
	if c.operations == nil || c.db == nil {
		return ctx, nil, errors.New("operation lock is not initialized")
	}
	release, err := c.operations.Acquire(ctx, exclusive)
	if err != nil {
		return ctx, nil, err
	}
	active := &activeOperation{lock: c.operations, exclusive: exclusive}
	active.active.Store(true)
	unlock := func() error {
		active.active.Store(false)
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return release(releaseCtx)
	}
	if !exclusive {
		if err := db.CheckMigrationCompatibility(ctx, c.db); err != nil {
			return ctx, nil, errors.Join(fmt.Errorf("checking operation compatibility: %w", err), unlock())
		}
	}
	return context.WithValue(ctx, operationContextKey{}, active), unlock, nil
}
