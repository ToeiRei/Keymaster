// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file reads the deploys and verifies of accounts from the audit log, as
// far back as asked.

package insight

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// The audit actions that record what was done to one account.
const (
	actionDeploy = "account.deploy"
	actionVerify = "account.verify"
)

// Op is one deploy or verify of an account.
type Op struct {
	At time.Time
	// Account is the account's ID as recorded.
	Account        string
	Deploy, Failed bool
}

// pageSize entries are read at once, maxEntries at most; var for tests.
var pageSize, maxEntries = 500, 20000

// History is what the audit log says about deploys and verifies, read from
// the newest entry back as far as asked for.
type History struct {
	// Ops are newest first.
	Ops []Op
	// Complete is set once the whole log is read, Capped once no more of it
	// is read, so anything before Since may be missing.
	Complete, Capped bool
	// Since is the time of the oldest entry read, Read their number.
	Since time.Time
	Read  int
	after client.AuditLogId
	// through is a time whose later entries are all read
	through time.Time
}

// Covers tells whether everything from from on is read, or as much as ever
// will be.
func (h History) Covers(from time.Time) bool {
	return h.Complete || h.Capped || !h.through.IsZero() && !from.Before(h.through)
}

// Missing tells whether entries at t may not have been read.
func (h History) Missing(t time.Time) bool { return h.Capped && !h.Complete && t.Before(h.Since) }

// ReadHistory reads on until h covers from. It reads page by page, and not
// more than a bounded number of entries.
func ReadHistory(ctx context.Context, cl client.Client, h History, from time.Time) (History, error) {
	// h may still be shown; appending must not write into it
	h.Ops = slices.Clip(h.Ops)
	for !h.Covers(from) {
		logs, err := cl.ListAuditLogs(ctx, h.after, pageSize)
		if err != nil {
			return h, err
		}
		var newest time.Time
		for _, l := range logs {
			if newest.Before(l.Timestamp) {
				newest = l.Timestamp
			}
			if h.Since.IsZero() || l.Timestamp.Before(h.Since) {
				h.Since = l.Timestamp
			}
			if op, ok := op(l); ok {
				h.Ops = append(h.Ops, op)
			}
		}
		h.Read += len(logs)
		if len(logs) < pageSize {
			h.Complete = true
			break
		}
		h.after = logs[len(logs)-1].Id
		// a whole page older than from: all further ones are older still
		if newest.Before(from) {
			h.through = from
		}
		h.Capped = h.Read >= maxEntries
	}
	slices.SortStableFunc(h.Ops, func(a, b Op) int { return b.At.Compare(a.At) })
	return h, nil
}

// op reads l as a deploy or verify of one account.
func op(l client.AuditLog) (Op, bool) {
	if l.Action != actionDeploy && l.Action != actionVerify {
		return Op{}, false
	}
	return Op{At: l.Timestamp, Account: Detail(l, "accountId"), Deploy: l.Action == actionDeploy, Failed: Result(l) != "" && Result(l) != "success"}, true
}

// Detail is the value of l's detail key, "" if it has none.
func Detail(l client.AuditLog, key string) string {
	for _, d := range l.Details {
		if d.Key == key {
			return d.Value
		}
	}
	return ""
}

// Result is how the action of l ended: "success", "error", "failed",
// "partial" or "" if it does not say.
func Result(l client.AuditLog) string { return Detail(l, "result") }

// AccountKey is the account ID as [Op] records it.
func AccountKey(id client.AccountId) string { return strconv.FormatInt(int64(id), 10) }
