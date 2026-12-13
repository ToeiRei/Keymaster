// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

type operationGate struct {
	bun.BaseModel `bun:"table:keymaster_operation_gate"`

	ID    int    `bun:"id,pk"`
	Owner string `bun:"owner,notnull"`
}

type operationWriter struct {
	bun.BaseModel `bun:"table:keymaster_operation_writers"`

	Token string `bun:"token,pk"`
}

// OperationLock coordinates maintenance with active writers across clients.
// Registrations persist after a crash and must be cleared manually.
type OperationLock struct {
	db *bun.DB
}

// NewOperationLock creates the bookkeeping tables required before migrations.
func NewOperationLock(ctx context.Context, db *bun.DB) (*OperationLock, error) {
	for _, model := range []any{(*operationGate)(nil), (*operationWriter)(nil)} {
		if _, err := db.NewCreateTable().Model(model).IfNotExists().Exec(ctx); err != nil {
			return nil, fmt.Errorf("creating operation lock table: %w", err)
		}
	}
	insert := db.NewInsert().Model(&operationGate{ID: 1})
	switch db.Dialect().Name() {
	case dialect.SQLite, dialect.PG:
		insert = insert.On("CONFLICT (id) DO NOTHING")
	case dialect.MySQL:
		insert = insert.On("DUPLICATE KEY UPDATE").Set("id = id")
	default:
		return nil, fmt.Errorf("unsupported operation lock dialect: %s", db.Dialect().Name())
	}
	if _, err := insert.Exec(ctx); err != nil {
		return nil, fmt.Errorf("initializing operation lock: %w", err)
	}
	return &OperationLock{db: db}, nil
}

// Acquire waits for a writer or exclusive maintenance registration.
// The returned release function must be called after the operation finishes.
func (l *OperationLock) Acquire(ctx context.Context, exclusive bool) (func(context.Context) error, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, fmt.Errorf("generating operation lock token: %w", err)
	}
	token := hex.EncodeToString(random[:])
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		acquired := false
		err := l.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
			// This update serializes decisions about the gate and writer rows.
			if _, err := tx.ExecContext(ctx, "UPDATE keymaster_operation_gate SET id = id WHERE id = ?", 1); err != nil {
				return err
			}
			var owner string
			if err := tx.NewSelect().Table("keymaster_operation_gate").
				Column("owner").Where("id = ?", 1).Scan(ctx, &owner); err != nil {
				return err
			}
			if owner != "" {
				return nil
			}
			if exclusive {
				count, err := tx.NewSelect().Table("keymaster_operation_writers").Count(ctx)
				if err != nil {
					return err
				}
				if count != 0 {
					return nil
				}
				if _, err := tx.NewUpdate().Model((*operationGate)(nil)).
					Set("owner = ?", token).Where("id = ?", 1).Exec(ctx); err != nil {
					return err
				}
			} else if _, err := tx.NewInsert().Model(&operationWriter{Token: token}).Exec(ctx); err != nil {
				return err
			}
			acquired = true
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("acquiring operation lock: %w", err)
		}
		if acquired {
			return func(ctx context.Context) error {
				var resultErr error
				var rows int64
				if exclusive {
					result, err := l.db.NewUpdate().Model((*operationGate)(nil)).
						Set("owner = ?", "").Where("id = ? AND owner = ?", 1, token).Exec(ctx)
					if err != nil {
						return fmt.Errorf("releasing maintenance lock: %w", err)
					}
					rows, resultErr = result.RowsAffected()
				} else {
					result, err := l.db.NewDelete().Model((*operationWriter)(nil)).
						Where("token = ?", token).Exec(ctx)
					if err != nil {
						return fmt.Errorf("releasing writer lock: %w", err)
					}
					rows, resultErr = result.RowsAffected()
				}
				if resultErr != nil {
					return fmt.Errorf("checking operation lock release: %w", resultErr)
				}
				if rows != 1 {
					return fmt.Errorf("operation lock registration was removed before release")
				}
				return nil
			}, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
