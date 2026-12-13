// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
)

// linkBatch is the most ids one IN list or one INSERT of ChangeLinks holds.
const linkBatch = 500

// ChangeLinks reads the links it changes, checks the changes against them in
// order and then writes them per kind: deletes and inserts in one statement
// per group of links, updates in one per group and expiry, audit entries in
// one. A group is all links of one account or of one key (see groupLinks).
func (c *Client) ChangeLinks(ctx context.Context, changes ...client.LinkChange) error {
	if err := client.CheckLinkChanges(changes); err != nil || len(changes) == 0 {
		return err
	}

	return c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		pairs := make([]client.LinkPair, len(changes))
		for i, ch := range changes {
			pairs[i] = ch.Pair()
		}
		existing, err := existingLinks(ctx, tx, pairs)
		if err != nil {
			return err
		}
		for _, ch := range changes {
			switch exists := existing[ch.Pair()]; {
			case ch.Kind == client.LinkCreate && exists:
				return i18n.NewError("errors.client.link_exists", ch.AccountId, ch.PublicKeyId)
			case ch.Kind != client.LinkCreate && !exists:
				return i18n.NewError("errors.client.link_not_found", ch.AccountId, ch.PublicKeyId)
			}
		}
		return c.writeLinkChanges(ctx, tx, changes)
	})
}

// linkGroup is links that share one side, one account or one key: column is
// that side, ids are the other side of each link.
type linkGroup struct {
	column, other string
	id            int
	ids           []int
}

// where narrows a query to the links of g with the other side in ids.
func (g linkGroup) where(ids []int) func(bun.QueryBuilder) bun.QueryBuilder {
	return func(q bun.QueryBuilder) bun.QueryBuilder {
		return q.Where("? = ?", bun.Ident(g.column), g.id).Where("? IN (?)", bun.Ident(g.other), bun.List(ids))
	}
}

// groupLinks groups pairs by the side with fewer distinct ids, so the links of
// one account or of one key are one group. A list of row values in IN needs
// a form per dialect (SQLite only through VALUES), so a query selects one
// group at a time with IN on one column.
func groupLinks(pairs []client.LinkPair) []linkGroup {
	accounts := map[client.AccountId]bool{}
	keys := map[client.PublicKeyId]bool{}
	for _, p := range pairs {
		accounts[p.AccountId], keys[p.PublicKeyId] = true, true
	}
	byAccount := len(accounts) <= len(keys)

	var groups []linkGroup
	index := map[int]int{}
	for _, p := range pairs {
		g, other := linkGroup{"account_id", "public_key_id", int(p.AccountId), nil}, int(p.PublicKeyId)
		if !byAccount {
			g, other = linkGroup{"public_key_id", "account_id", int(p.PublicKeyId), nil}, int(p.AccountId)
		}
		i, ok := index[g.id]
		if !ok {
			i, index[g.id] = len(groups), len(groups)
			groups = append(groups, g)
		}
		groups[i].ids = append(groups[i].ids, other)
	}
	return groups
}

// eachGroup calls fn for every group of pairs, with at most linkBatch ids.
func eachGroup(pairs []client.LinkPair, fn func(g linkGroup, ids []int) error) error {
	for _, g := range groupLinks(pairs) {
		for ids := range slices.Chunk(g.ids, linkBatch) {
			if err := fn(g, ids); err != nil {
				return err
			}
		}
	}
	return nil
}

// existingLinks are those of pairs that exist.
func existingLinks(ctx context.Context, tx bun.Tx, pairs []client.LinkPair) (map[client.LinkPair]bool, error) {
	existing := make(map[client.LinkPair]bool, len(pairs))
	err := eachGroup(pairs, func(g linkGroup, ids []int) error {
		var models []db.LinkModel
		if err := tx.NewSelect().Model(&models).ApplyQueryBuilder(g.where(ids)).Scan(ctx); err != nil {
			return err
		}
		for _, m := range models {
			existing[client.LinkPair{client.AccountId(m.AccountId), client.PublicKeyId(m.PublicKeyId)}] = true
		}
		return nil
	})
	return existing, err
}

// expiryUpdate is the links that get the same expiry.
type expiryUpdate struct {
	expiresAt time.Time
	pairs     []client.LinkPair
}

func (c *Client) writeLinkChanges(ctx context.Context, tx bun.Tx, changes []client.LinkChange) error {
	var deletes []client.LinkPair
	var updates []expiryUpdate
	var inserts []db.LinkModel
	for _, ch := range changes {
		switch ch.Kind {
		case client.LinkCreate:
			inserts = append(inserts, db.LinkModel{AccountId: int(ch.AccountId), PublicKeyId: int(ch.PublicKeyId), ExpiresAt: nullTime(ch.ExpiresAt)})
		case client.LinkUpdate:
			i := slices.IndexFunc(updates, func(u expiryUpdate) bool { return u.expiresAt.Equal(ch.ExpiresAt) })
			if i < 0 {
				i = len(updates)
				updates = append(updates, expiryUpdate{ch.ExpiresAt, nil})
			}
			updates[i].pairs = append(updates[i].pairs, ch.Pair())
		case client.LinkDelete:
			deletes = append(deletes, ch.Pair())
		}
	}

	err := eachGroup(deletes, func(g linkGroup, ids []int) error {
		_, err := tx.NewDelete().Model((*db.LinkModel)(nil)).ApplyQueryBuilder(g.where(ids)).Exec(ctx)
		return err
	})
	if err != nil {
		return err
	}

	for _, u := range updates {
		err := eachGroup(u.pairs, func(g linkGroup, ids []int) error {
			_, err := tx.NewUpdate().Model((*db.LinkModel)(nil)).
				Set("? = ?", bun.Ident("expires_at"), nullTime(u.expiresAt)).
				ApplyQueryBuilder(g.where(ids)).
				Exec(ctx)
			return err
		})
		if err != nil {
			return err
		}
	}

	for batch := range slices.Chunk(inserts, linkBatch) {
		if _, err := tx.NewInsert().Model(&batch).Exec(ctx); err != nil {
			return err
		}
	}

	logs := make([]db.AuditLogModel, len(changes))
	for i, ch := range changes {
		var err error
		if logs[i], err = c.newAuditLog(linkAudit(ch)); err != nil {
			return err
		}
	}
	for batch := range slices.Chunk(logs, linkBatch) {
		if _, err := tx.NewInsert().Model(&batch).Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

// linkAudit is the audit entry of a link change, the same for ChangeLinks and
// CreateLink, UpdateLink and DeleteLink.
func linkAudit(ch client.LinkChange) (string, client.AuditLogDetails) {
	details := client.AuditLogDetails{
		{Key: "accountId", Value: strconv.Itoa(int(ch.AccountId))},
		{Key: "publicKeyId", Value: strconv.Itoa(int(ch.PublicKeyId))},
	}
	switch ch.Kind {
	case client.LinkCreate:
		return "link.create", append(details, client.AuditLogDetail{Key: "expiresAt", Value: auditTime(ch.ExpiresAt)})
	case client.LinkUpdate:
		return "link.update", append(details, client.AuditLogDetail{Key: "expiresAt", Value: auditTime(ch.ExpiresAt)})
	}
	return "link.delete", details
}
