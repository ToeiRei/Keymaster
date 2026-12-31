// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package migrations

import (
	"context"
	"strings"

	"github.com/uptrace/bun"
)

// plainHostAccount is what this migration needs of the accounts table.
type plainHostAccount struct {
	bun.BaseModel `bun:"table:accounts"`

	ID       int    `bun:"id,pk"`
	Username string `bun:"username"`
	Host     string `bun:"host"`
	Port     int    `bun:"port"`
}

func init() {
	// what the hosts were is not kept, and older versions take them as they are
	Migrations.MustRegister(plainHostsUp, func(context.Context, *bun.DB) error { return nil })
}

// plainHostsUp takes IPv6 hosts out of their brackets. Keymaster connected to
// its own machine for those, so what it saw there is dropped. An account whose
// host has another one for the same user is switched off instead, or the two
// would overwrite each other's keys.
func plainHostsUp(ctx context.Context, db *bun.DB) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var accounts []plainHostAccount
		if err := tx.NewSelect().Model(&accounts).Order("id").Scan(ctx); err != nil {
			return err
		}
		type address struct {
			username, host string
			port           int
		}
		taken := map[address]bool{}
		for _, a := range accounts {
			taken[address{a.Username, a.Host, a.Port}] = true
		}
		for _, a := range accounts {
			if !strings.ContainsAny(a.Host, "[]") {
				continue
			}
			q := tx.NewUpdate().Model((*plainHostAccount)(nil)).Where("id = ?", a.ID).
				Set("connector_cache = ?", "").Set("is_dirty = ?", true)
			host := strings.TrimSpace(a.Host)
			host = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"))
			if to := (address{a.Username, host, a.Port}); taken[to] {
				q = q.Set("is_active = ?", false)
			} else if host != "" && !strings.ContainsAny(host, "[]") {
				q = q.Set("host = ?", host)
				taken[to] = true
			}
			if _, err := q.Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}
