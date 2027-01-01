// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/uptrace/bun"
)

// This file records what each audit entry changed. Every change compares the
// rows it touches before and after, in its own transaction; rollback.go
// applies the differences backwards.

// DefaultKeepChanges is how many days changes are kept unless configured.
const DefaultKeepChanges = 30

// Kinds of recorded rows, parents before what refers to them.
const (
	keyRow        = "public_key"
	accountRow    = "account"
	tagRow        = "tag"
	keyTagRow     = "public_key_tag"
	accountTagRow = "account_tag"
	ruleRow       = "rule"
	deviceRow     = "device"
)

var rowKinds = []string{keyRow, accountRow, tagRow, keyTagRow, accountTagRow, ruleRow, deviceRow}

// rowField is a field of a model that people change, and its name in audit
// details. What Keymaster itself stores in a row is none.
type rowField struct {
	name, detail string
	secret       bool
}

var rowFields = map[string][]rowField{
	keyRow: {{"Algorithm", "algorithm", false}, {"Data", "data", false}, {"Comment", "comment", false},
		{"Description", "description", false}, {"ExpiresAt", "expiresAt", false}},
	accountRow: {{"Username", "username", false}, {"Host", "host", false}, {"Port", "port", false}, {"Description", "description", false},
		{"IsActive", "active", false}, {"Connector", "connector", false}, {secretField, "connectorSecret", true}},
	tagRow:        {{"Color", "color", false}, {"Description", "description", false}},
	keyTagRow:     {{"Tag", "tag", false}},
	accountTagRow: {{"Tag", "tag", false}},
	ruleRow: {{"PublicKeyId", "publicKeyId", false}, {"PublicKeyTag", "publicKeyTag", false}, {"AccountId", "accountId", false},
		{"AccountTag", "accountTag", false}, {"ExpiresAt", "expiresAt", false}},
	deviceRow: {{"Name", "name", false}, {"PublicKey", "data", false}, {"IsActive", "active", false}},
}

// cacheField of an account is what its connector knows of the host.
const cacheField = "ConnectorCache"

// serialField of an account is the version of the key in its secretField.
const (
	serialField = "Serial"
	secretField = "ConnectorSecret"
)

// addressFields of an account say which host it is.
var addressFields = []string{"Username", "Host", "Port", "Connector"}

type rowKey struct{ kind, id string }

// values are the fields of a row as JSON.
type values map[string]json.RawMessage

type rows map[rowKey]values

// touched names the rows a change is about to touch.
type touched struct {
	keys, keyTags, keyRules             []int // by public key id
	accounts, accountTags, accountRules []int // by account id
	rules, devices                      []int
	tags                                []string // with all that use them
}

// watch holds the rows of a change as they were before it.
type watch struct {
	touched
	before rows
	// onHost changes go with one on a host, so a rollback leaves them.
	onHost bool
}

// newWatch reads the rows a change is about to touch. One that only adds
// rows needs no reading: a watch{} literal does.
func newWatch(ctx context.Context, idb bun.IDB, t touched) (watch, error) {
	before, err := t.read(ctx, idb)
	return watch{t, before, false}, err
}

func utc(t *sql.NullTime) {
	if t.Valid {
		t.Time = t.Time.UTC()
	} else {
		t.Time = time.Time{}
	}
}

// valuesOf are the fields of a model.
func valuesOf(model any) (values, error) {
	switch m := model.(type) {
	case *db.PublicKeyModel:
		utc(&m.ExpiresAt)
	case *db.RuleModel:
		utc(&m.ExpiresAt)
	case *db.AccountModel:
		utc(&m.LastContactAt)
		utc(&m.LastFailureAt)
	}
	raw, err := json.Marshal(model)
	if err != nil {
		return nil, err
	}
	var v values
	return v, json.Unmarshal(raw, &v)
}

// readRows adds the rows q finds to out.
func readRows[M any](ctx context.Context, idb bun.IDB, out rows, key func(*M) rowKey, where func(*bun.SelectQuery) *bun.SelectQuery) error {
	var models []M
	if err := where(idb.NewSelect().Model(&models)).Scan(ctx); err != nil {
		return err
	}
	for i := range models {
		v, err := valuesOf(&models[i])
		if err != nil {
			return err
		}
		out[key(&models[i])] = v
	}
	return nil
}

func keyTagKey(m *db.PublicKeyTagModel) rowKey {
	return rowKey{keyTagRow, strconv.Itoa(m.PublicKeyId) + "/" + m.Tag}
}
func accountTagKey(m *db.AccountTagModel) rowKey {
	return rowKey{accountTagRow, strconv.Itoa(m.AccountId) + "/" + m.Tag}
}
func ruleKey(m *db.RuleModel) rowKey { return rowKey{ruleRow, strconv.Itoa(m.ID)} }

func (t touched) read(ctx context.Context, idb bun.IDB) (rows, error) {
	out := rows{}
	in := func(column string, list any) func(*bun.SelectQuery) *bun.SelectQuery {
		return func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Where("? IN (?)", bun.Ident(column), bun.List(list))
		}
	}
	var err error
	read := func(n int, fn func() error) {
		if n > 0 && err == nil {
			err = fn()
		}
	}
	read(len(t.keys), func() error {
		return readRows(ctx, idb, out, func(m *db.PublicKeyModel) rowKey { return rowKey{keyRow, strconv.Itoa(m.ID)} }, in("id", t.keys))
	})
	read(len(t.accounts), func() error {
		return readRows(ctx, idb, out, func(m *db.AccountModel) rowKey { return rowKey{accountRow, strconv.Itoa(m.ID)} }, in("id", t.accounts))
	})
	read(len(t.devices), func() error {
		return readRows(ctx, idb, out, func(m *db.DeviceModel) rowKey { return rowKey{deviceRow, strconv.Itoa(m.ID)} }, in("id", t.devices))
	})
	read(len(t.tags), func() error {
		return readRows(ctx, idb, out, func(m *db.TagModel) rowKey { return rowKey{tagRow, m.Name} }, in("name", t.tags))
	})
	read(len(t.keyTags), func() error { return readRows(ctx, idb, out, keyTagKey, in("public_key_id", t.keyTags)) })
	read(len(t.accountTags), func() error { return readRows(ctx, idb, out, accountTagKey, in("account_id", t.accountTags)) })
	read(len(t.tags), func() error { return readRows(ctx, idb, out, keyTagKey, in("tag", t.tags)) })
	read(len(t.tags), func() error { return readRows(ctx, idb, out, accountTagKey, in("tag", t.tags)) })
	read(len(t.rules), func() error { return readRows(ctx, idb, out, ruleKey, in("id", t.rules)) })
	read(len(t.keyRules), func() error { return readRows(ctx, idb, out, ruleKey, in("public_key_id", t.keyRules)) })
	read(len(t.accountRules), func() error { return readRows(ctx, idb, out, ruleKey, in("account_id", t.accountRules)) })
	read(len(t.tags), func() error { return readRows(ctx, idb, out, ruleKey, in("public_key_tag", t.tags)) })
	read(len(t.tags), func() error { return readRows(ctx, idb, out, ruleKey, in("account_tag", t.tags)) })
	return out, err
}

// change is how one row changed; a nil side is a row that was not there. If
// it was there on both, only the fields that differ are in it.
type change struct {
	rowKey
	old, new values
}

// diff lists the changes from before to after in an order that works: what
// refers to a row goes before it and comes after it.
func diff(before, after rows) []change {
	var gone, changed, added []change
	for key, old := range before {
		now, ok := after[key]
		if !ok {
			gone = append(gone, change{key, old, nil})
			continue
		}
		c := change{key, values{}, values{}}
		for _, f := range rowFields[key.kind] {
			if string(old[f.name]) != string(now[f.name]) {
				c.old[f.name], c.new[f.name] = old[f.name], now[f.name]
			}
		}
		if len(c.new) == 0 {
			continue
		}
		if key.kind == accountRow && slices.ContainsFunc(addressFields, func(f string) bool { return c.new[f] != nil }) {
			// it describes the old host, which a rollback brings back
			c.old[cacheField] = old[cacheField]
			for _, f := range addressFields {
				c.old[f] = old[f]
			}
		}
		if key.kind == accountRow && c.new[secretField] != nil {
			c.old[serialField] = old[serialField]
		}
		changed = append(changed, c)
	}
	for key, now := range after {
		if _, ok := before[key]; !ok {
			added = append(added, change{key, nil, now})
		}
	}
	order := func(a, b change) int {
		return cmp.Or(cmp.Compare(slices.Index(rowKinds, a.kind), slices.Index(rowKinds, b.kind)), cmp.Compare(len(a.id), len(b.id)), cmp.Compare(a.id, b.id))
	}
	slices.SortFunc(gone, func(a, b change) int { return order(b, a) })
	slices.SortFunc(changed, order)
	slices.SortFunc(added, order)
	return slices.Concat(gone, changed, added)
}

// changeKeeper knows how long to keep changes and when old ones were deleted
// last.
type changeKeeper struct {
	days   int
	mu     sync.Mutex
	pruned time.Time
}

func newChangeKeeper(days int) *changeKeeper {
	return &changeKeeper{days: cmp.Or(days, DefaultKeepChanges)}
}

// prune deletes the changes that are too old, once an hour.
func (k *changeKeeper) prune(ctx context.Context, idb bun.IDB) error {
	now := time.Now()
	k.mu.Lock()
	due := now.Sub(k.pruned) >= time.Hour
	if due {
		k.pruned = now
	}
	k.mu.Unlock()
	if !due {
		return nil
	}
	_, err := idb.NewDelete().Model((*db.AuditChangeModel)(nil)).
		Where("created_at < ?", k.keptSince(now).Unix()).Exec(ctx)
	return err
}

// keptSince is from when on changes are kept.
func (k *changeKeeper) keptSince(now time.Time) time.Time {
	return now.AddDate(0, 0, -max(k.days, 0))
}

// writeChange is [Core.writeAuditLog] for a change of the rows w watched.
func (c *Core) writeChange(ctx context.Context, tx bun.IDB, action string, details api.AuditLogDetails, w watch) error {
	entry, err := c.newAuditLog(ctx, action, details)
	if err != nil {
		return err
	}
	if _, err := tx.NewInsert().Model(&entry).Exec(ctx); err != nil {
		return err
	}
	if err := c.changes.prune(ctx, tx); err != nil || c.changes.days < 0 {
		return err
	}
	after, err := w.read(ctx, tx)
	if err != nil {
		return err
	}
	return storeChanges(ctx, tx, entry.ID, w.onHost, diff(w.before, after))
}

func storeChanges(ctx context.Context, tx bun.IDB, entry int, onHost bool, changes []change) error {
	now := time.Now().Unix()
	stored := func(v values) (sql.NullString, error) {
		if v == nil {
			return sql.NullString{}, nil
		}
		raw, err := json.Marshal(v)
		return sql.NullString{String: string(raw), Valid: true}, err
	}
	models := make([]db.AuditChangeModel, len(changes))
	for i, c := range changes {
		before, err := stored(c.old)
		if err != nil {
			return err
		}
		after, err := stored(c.new)
		if err != nil {
			return err
		}
		models[i] = db.AuditChangeModel{AuditId: entry, CreatedAt: now, Kind: c.kind, Record: c.id, OnHost: onHost, OldValues: before, NewValues: after}
	}
	for batch := range slices.Chunk(models, auditBatch) {
		if _, err := tx.NewInsert().Model(&batch).Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

// changeOf is the way back of storeChanges.
func changeOf(m db.AuditChangeModel) (change, error) {
	c := change{rowKey: rowKey{m.Kind, m.Record}}
	for _, side := range []struct {
		stored sql.NullString
		values *values
	}{{m.OldValues, &c.old}, {m.NewValues, &c.new}} {
		if side.stored.Valid {
			if err := json.Unmarshal([]byte(side.stored.String), side.values); err != nil {
				return c, fmt.Errorf("change %d is damaged", m.ID)
			}
		}
	}
	return c, nil
}

// record names the record a row belongs to.
func (k rowKey) record() api.Record {
	id, _, _ := strings.Cut(k.id, "/")
	n, _ := strconv.Atoi(id)
	switch k.kind {
	case accountRow, accountTagRow:
		return api.Record{Kind: api.AccountRecord, Id: n}
	case ruleRow:
		return api.Record{Kind: api.RuleRecord, Id: n}
	case tagRow:
		return api.Record{Kind: api.TagRecord, Name: k.id}
	case deviceRow:
		return api.Record{Kind: api.DeviceRecord, Id: n}
	default:
		return api.Record{Kind: api.PublicKeyRecord, Id: n}
	}
}

// shown are the changes for people: without secrets and without what
// Keymaster stores for itself.
func (c change) shown() []api.AuditChange {
	var out []api.AuditChange
	for _, f := range rowFields[c.kind] {
		before, after := c.old[f.name], c.new[f.name]
		if string(before) == string(after) || c.new != nil && after == nil {
			continue
		}
		shown := api.AuditChange{Record: c.record(), Field: f.detail, Secret: f.secret}
		if !f.secret {
			shown.Before, shown.After = text(before), text(after)
			if shown.Before == shown.After {
				continue // an empty value of a new or deleted record
			}
		}
		out = append(out, shown)
	}
	return out
}

// text renders a value as audit details do.
func text(raw json.RawMessage) string {
	if raw == nil {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var null struct {
		Time  *time.Time
		Int64 *int64
		Valid bool
	}
	if raw[0] != '{' || json.Unmarshal(raw, &null) != nil {
		return string(raw)
	}
	switch {
	case null.Time != nil && !null.Valid:
		return "never"
	case null.Time != nil:
		return auditTime(*null.Time)
	case null.Int64 != nil && null.Valid:
		return strconv.FormatInt(*null.Int64, 10)
	}
	return ""
}

// withChanges adds to entries, newest first, what they changed.
func (c *Core) withChanges(ctx context.Context, entries []api.AuditLog) error {
	if len(entries) == 0 {
		return nil
	}
	var models []db.AuditChangeModel
	if err := c.bun.NewSelect().Model(&models).
		Where("audit_id BETWEEN ? AND ?", int(entries[len(entries)-1].Id), int(entries[0].Id)).
		Order("id").Scan(ctx); err != nil {
		return err
	}
	byEntry := map[api.AuditLogId][]api.AuditChange{}
	for _, m := range models {
		ch, err := changeOf(m)
		if err != nil {
			continue // the entry itself is worth more
		}
		id := api.AuditLogId(m.AuditId)
		byEntry[id] = append(byEntry[id], ch.shown()...)
	}
	for i := range entries {
		entries[i].Changes = byEntry[entries[i].Id]
	}
	return nil
}
