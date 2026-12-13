// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
	"github.com/uptrace/bun/schema"
)

// linkBatch is the most links one statement of ChangeLinks writes. bun puts
// the values into the SQL text, so no bind parameter limit applies; the bound
// keeps a statement around 100 KB and MySQL's range optimizer within its
// memory for the IN list.
const linkBatch = 500

// errLinkMissing says an update or delete of ChangeLinks found no link.
var errLinkMissing = errors.New("link to change is missing")

// ChangeLinks writes all changes in a few statements, whatever their number:
// one DELETE, one UPDATE, one INSERT of links and one INSERT of audit entries
// per linkBatch. If that fails it cannot tell which change failed, so it
// replays the changes one by one, as separate calls would run, and returns
// the error of the first failing one. If the data changed in between and the
// replay succeeds, its result stands.
func (c *Client) ChangeLinks(ctx context.Context, changes ...client.LinkChange) (err error) {
	done := logOperation(ctx, "link.change", "count", len(changes))
	defer func() { done(err) }()
	ctx, release, err := c.beginOperation(ctx, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	if err := client.CheckLinkChanges(changes); err != nil || len(changes) == 0 {
		return err
	}

	err = c.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return c.writeLinkChanges(ctx, tx, changes)
	})
	if err == nil {
		return nil
	}

	return c.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		for _, ch := range changes {
			var err error
			switch ch.Kind {
			case client.LinkCreate:
				_, err = cl.CreateLink(ctx, ch.AccountId, ch.PublicKeyId, ch.ExpiresAt)
			case client.LinkUpdate:
				_, err = cl.UpdateLink(ctx, ch.AccountId, ch.PublicKeyId, ch.ExpiresAt)
			default:
				err = cl.DeleteLink(ctx, ch.AccountId, ch.PublicKeyId)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// pairList renders (account, key) pairs as the row values of an IN list:
// (1, 2), (3, 4).
type pairList [][]int

func (p pairList) AppendQuery(_ schema.QueryGen, b []byte) ([]byte, error) {
	for i, pair := range p {
		if i > 0 {
			b = append(b, ", "...)
		}
		b = append(b, '(')
		b = strconv.AppendInt(b, int64(pair[0]), 10)
		b = append(b, ", "...)
		b = strconv.AppendInt(b, int64(pair[1]), 10)
		b = append(b, ')')
	}
	return b, nil
}

func (c *Client) writeLinkChanges(ctx context.Context, tx bun.Tx, changes []client.LinkChange) error {
	// SQLite and Postgres count the rows an UPDATE matches, so expiries are
	// updated in place, which keeps a SQLite row at its place. MySQL counts
	// only changed rows; there an update deletes and inserts the row again,
	// which InnoDB stores at the same place of the primary key. links has no
	// other columns (see TestLinkModelColumns).
	sqlite := tx.Dialect().Name() == dialect.SQLite
	inPlace := tx.Dialect().Name() != dialect.MySQL
	var gone [][]int
	var updates []client.LinkChange
	var inserts []db.LinkModel
	for _, ch := range changes {
		pair := []int{int(ch.AccountId), int(ch.PublicKeyId)}
		link := db.LinkModel{AccountId: pair[0], PublicKeyId: pair[1], ExpiresAt: nullTime(ch.ExpiresAt)}
		switch {
		case ch.Kind == client.LinkDelete:
			gone = append(gone, pair)
		case ch.Kind == client.LinkUpdate && inPlace:
			updates = append(updates, ch)
		case ch.Kind == client.LinkUpdate:
			gone = append(gone, pair)
			inserts = append(inserts, link)
		default:
			inserts = append(inserts, link)
		}
	}

	// SQLite takes a list of row values only from a subquery.
	inPairs := "(account_id, public_key_id) IN (?)"
	if sqlite {
		inPairs = "(account_id, public_key_id) IN (VALUES ?)"
	}

	for batch := range slices.Chunk(gone, linkBatch) {
		res, err := tx.NewDelete().
			Model((*db.LinkModel)(nil)).
			Where(inPairs, pairList(batch)).
			Exec(ctx)
		if err := allRows(res, err, len(batch)); err != nil {
			return err
		}
	}

	for batch := range slices.Chunk(updates, linkBatch) {
		pairs := make([][]int, len(batch))
		args := make([]any, 0, 3*len(batch))
		for i, ch := range batch {
			pairs[i] = []int{int(ch.AccountId), int(ch.PublicKeyId)}
			args = append(args, pairs[i][0], pairs[i][1], nullTime(ch.ExpiresAt))
		}
		res, err := tx.NewUpdate().
			Model((*db.LinkModel)(nil)).
			Set("expires_at = CASE "+strings.Repeat("WHEN account_id = ? AND public_key_id = ? THEN ? ", len(batch))+"ELSE expires_at END", args...).
			Where(inPairs, pairList(pairs)).
			Exec(ctx)
		if err := allRows(res, err, len(batch)); err != nil {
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
		// Without RETURNING the ids are not read back, which on Postgres
		// saves the round trip that prepares a statement with result rows.
		if _, err := tx.NewInsert().Model(&batch).Returning("").Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

// allRows checks that a statement touched all want rows.
func allRows(res interface{ RowsAffected() (int64, error) }, err error, want int) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != int64(want) {
		return errLinkMissing
	}
	return nil
}

// linkAudit is the audit entry CreateLink, UpdateLink or DeleteLink writes
// for the change.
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
