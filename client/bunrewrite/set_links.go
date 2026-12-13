// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/uptrace/bun"
)

// linkBatch is the most ids one IN list or one INSERT of setLinks holds.
const linkBatch = 500

func (c *Client) SetLinksForAccount(ctx context.Context, accountId client.AccountId, keys map[client.PublicKeyId]time.Time) error {
	want := make(map[int]time.Time, len(keys))
	for id, expiresAt := range keys {
		want[int(id)] = expiresAt
	}
	return c.setLinks(ctx, linkSide{"account_id", "public_key_id", int(accountId)}, want)
}

func (c *Client) SetLinksForPublicKey(ctx context.Context, publicKeyId client.PublicKeyId, accounts map[client.AccountId]time.Time) error {
	want := make(map[int]time.Time, len(accounts))
	for id, expiresAt := range accounts {
		want[int(id)] = expiresAt
	}
	return c.setLinks(ctx, linkSide{"public_key_id", "account_id", int(publicKeyId)}, want)
}

// linkSide is the links of one account or one key: column is that side,
// other the side the ids of setLinks name.
type linkSide struct {
	column, other string
	id            int
}

// link is the link of s to other.
func (s linkSide) link(other int, expiresAt time.Time) db.LinkModel {
	if s.column == "account_id" {
		return db.LinkModel{AccountId: s.id, PublicKeyId: other, ExpiresAt: nullTime(expiresAt)}
	}
	return db.LinkModel{AccountId: other, PublicKeyId: s.id, ExpiresAt: nullTime(expiresAt)}
}

// where narrows a query to the links of s, with the other side in ids unless
// ids is nil.
func (s linkSide) where(ids []int) func(bun.QueryBuilder) bun.QueryBuilder {
	return func(q bun.QueryBuilder) bun.QueryBuilder {
		q = q.Where("? = ?", bun.Ident(s.column), s.id)
		if ids != nil {
			q = q.Where("? IN (?)", bun.Ident(s.other), bun.List(ids))
		}
		return q
	}
}

// expiryUpdate is the links that get the same expiry.
type expiryUpdate struct {
	expiresAt time.Time
	ids       []int
}

// setLinks makes want the links of s: it reads them, then deletes, updates
// per expiry and inserts in one statement per batch, and writes one audit
// entry per change, in id order.
func (c *Client) setLinks(ctx context.Context, s linkSide, want map[int]time.Time) error {
	return c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var models []db.LinkModel
		if err := tx.NewSelect().Model(&models).ApplyQueryBuilder(s.where(nil)).Scan(ctx); err != nil {
			return err
		}
		had := make(map[int]time.Time, len(models))
		for _, m := range models {
			other := m.PublicKeyId
			if s.column == "public_key_id" {
				other = m.AccountId
			}
			had[other] = m.ExpiresAt.Time // zero when NULL
		}

		var deletes []int
		var updates []expiryUpdate
		var inserts []db.LinkModel
		var logs []db.AuditLogModel
		all := maps.Clone(had)
		maps.Copy(all, want)
		for _, id := range slices.Sorted(maps.Keys(all)) {
			expiresAt, wanted := want[id]
			old, exists := had[id]
			l := s.link(id, expiresAt)
			var action string
			switch {
			case wanted && !exists:
				action = "link.create"
				inserts = append(inserts, l)
			case wanted && !old.Equal(expiresAt):
				action = "link.update"
				i := slices.IndexFunc(updates, func(u expiryUpdate) bool { return u.expiresAt.Equal(expiresAt) })
				if i < 0 {
					i = len(updates)
					updates = append(updates, expiryUpdate{expiresAt, nil})
				}
				updates[i].ids = append(updates[i].ids, id)
			case !wanted:
				action = "link.delete"
				deletes = append(deletes, id)
			default:
				continue
			}
			log, err := c.newAuditLog(linkAudit(action, client.AccountId(l.AccountId), client.PublicKeyId(l.PublicKeyId), expiresAt))
			if err != nil {
				return err
			}
			logs = append(logs, log)
		}

		for batch := range slices.Chunk(deletes, linkBatch) {
			if _, err := tx.NewDelete().Model((*db.LinkModel)(nil)).ApplyQueryBuilder(s.where(batch)).Exec(ctx); err != nil {
				return err
			}
		}
		for _, u := range updates {
			for batch := range slices.Chunk(u.ids, linkBatch) {
				_, err := tx.NewUpdate().Model((*db.LinkModel)(nil)).
					Set("? = ?", bun.Ident("expires_at"), nullTime(u.expiresAt)).
					ApplyQueryBuilder(s.where(batch)).
					Exec(ctx)
				if err != nil {
					return err
				}
			}
		}
		for batch := range slices.Chunk(inserts, linkBatch) {
			if _, err := tx.NewInsert().Model(&batch).Exec(ctx); err != nil {
				return err
			}
		}
		for batch := range slices.Chunk(logs, linkBatch) {
			if _, err := tx.NewInsert().Model(&batch).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

// linkAudit is the audit entry of a link change, the same for setLinks and
// CreateLink, UpdateLink and DeleteLink. A delete has no expiry.
func linkAudit(action string, accountId client.AccountId, publicKeyId client.PublicKeyId, expiresAt time.Time) (string, client.AuditLogDetails) {
	details := client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(accountId))},
		{Key: "publicKeyId", Value: strconv.Itoa(int(publicKeyId))},
	}
	if action != "link.delete" {
		details = append(details, client.AuditLogDetail{Key: "expiresAt", Value: auditTime(expiresAt)})
	}
	return action, details
}
