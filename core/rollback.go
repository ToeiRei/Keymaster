// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
)

// onHostActions have effects a rollback cannot take back.
var onHostActions = []string{
	"account.onboard", "account.decommission", "account.rotate_key", "account.transfer", "data.import", "server.password",
}

// errPreview takes back the transaction of a rollback that only shows.
var errPreview = errors.New("preview")

// PreviewRollback implements [api.Service].
func (c *Core) PreviewRollback(ctx context.Context, id api.DeviceId, since time.Time) (api.Rollback, error) {
	return c.rollback(ctx, id, since, "", true)
}

// RollbackDevice implements [api.Service].
func (c *Core) RollbackDevice(ctx context.Context, id api.DeviceId, since time.Time, digest string) (api.Rollback, error) {
	return c.rollback(ctx, id, since, digest, false)
}

func (c *Core) rollback(ctx context.Context, id api.DeviceId, from time.Time, digest string, preview bool) (api.Rollback, error) {
	var result api.Rollback
	err := c.atomically(ctx, func(ctx context.Context, c *Core) error {
		device, err := getDevice(ctx, c.bun, id)
		if err != nil {
			return err
		}
		since := from.Unix()
		var entries []*db.AuditLogModel
		if err := c.bun.NewSelect().Model(&entries).Where("device_id = ?", device.ID).Order("id DESC").Scan(ctx); err != nil {
			return err
		}
		var changes []db.AuditChangeModel
		if err := c.bun.NewSelect().Model(&changes).Where("created_at >= ?", since).
			Where("audit_id IN (?)", c.bun.NewSelect().Model((*db.AuditLogModel)(nil)).Column("id").Where("device_id = ?", device.ID)).
			Order("id DESC").Scan(ctx); err != nil {
			return err
		}

		u := undo{idb: c.bun, first: rows{}, seen: map[rowKey]bool{}}
		for _, m := range changes {
			if m.OnHost {
				continue
			}
			ch, err := changeOf(m)
			if err != nil {
				return err
			}
			if err := u.change(ctx, ch, m.AuditId); err != nil {
				return err
			}
		}
		now := rows{}
		for key := range u.seen {
			v, err := readRow(ctx, c.bun, key)
			if err != nil {
				return err
			}
			if v != nil {
				now[key] = v
			}
		}
		undone := diff(u.first, now)

		result = api.Rollback{Kept: u.kept}
		for _, ch := range undone {
			result.Undone = append(result.Undone, ch.shown()...)
		}
		for _, e := range entries {
			if e.Timestamp.Unix() >= since && (slices.Contains(onHostActions, e.Action) || slices.Contains(u.onHosts, e.ID)) {
				result.OnHosts = append(result.OnHosts, modelToClientAuditLog(*e))
			}
		}
		if result.Digest, err = rollbackDigest(result, changes); err != nil {
			return err
		}
		if !preview && digest != result.Digest {
			return api.ErrRollbackChanged
		}
		dirty, err := c.listAccountsDirty(ctx)
		if err != nil {
			return err
		}
		for _, a := range dirty {
			result.Accounts = append(result.Accounts, a.Id)
		}
		if preview {
			return errPreview
		}

		entry, err := c.newAuditLog(ctx, "device.rollback", append(deviceAudit(device),
			api.AuditLogDetail{Key: "since", Value: from.UTC().Format(time.RFC3339)},
			api.AuditLogDetail{Key: "undone", Value: strconv.Itoa(len(result.Undone))},
			api.AuditLogDetail{Key: "kept", Value: strconv.Itoa(len(result.Kept))}))
		if err != nil {
			return err
		}
		if _, err := c.bun.NewInsert().Model(&entry).Exec(ctx); err != nil {
			return err
		}
		return storeChanges(ctx, c.bun, entry.ID, false, undone)
	})
	if err != nil && !errors.Is(err, errPreview) {
		return api.Rollback{}, err
	}
	return result, nil
}

// rollbackDigest stands for what a rollback does. Secrets are not in it, as it
// leaves the core; the ids of the changes tell them apart. Neither are the
// accounts: others may deploy them meanwhile.
func rollbackDigest(r api.Rollback, changes []db.AuditChangeModel) (string, error) {
	ids := make([]int, len(changes))
	for i, m := range changes {
		ids[i] = m.ID
	}
	hosts := make([]api.AuditLogId, len(r.OnHosts))
	for i, l := range r.OnHosts {
		hosts[i] = l.Id
	}
	raw, err := json.Marshal([]any{r.Undone, r.Kept, hosts, ids})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// undo takes changes back, newest first.
type undo struct {
	idb bun.IDB
	// first are the rows as they were before, of those seen.
	first rows
	seen  map[rowKey]bool
	kept  []api.AuditChange
	// onHosts are the audit entries of new accounts that Keymaster reached.
	onHosts []int
}

func (u *undo) keep(ch change, field rowField, now values) {
	kept := api.AuditChange{Record: ch.record(), Field: field.detail, Secret: field.secret}
	if !field.secret {
		kept.Before, kept.After = text(ch.old[field.name]), text(now[field.name])
	}
	if !slices.ContainsFunc(u.kept, func(k api.AuditChange) bool { return k.Record == kept.Record && k.Field == kept.Field }) {
		u.kept = append(u.kept, kept)
	}
}

// keepAll reports that a row stays as it is.
func (u *undo) keepAll(ch change, now values) {
	if ch.kind == keyTagRow || ch.kind == accountTagRow {
		u.keep(ch, rowFields[ch.kind][0], now)
		return
	}
	u.keep(ch, rowField{}, nil)
}

func (u *undo) change(ctx context.Context, ch change, entry int) error {
	now, err := readRow(ctx, u.idb, ch.rowKey)
	if err != nil {
		return err
	}
	if !u.seen[ch.rowKey] {
		u.seen[ch.rowKey] = true
		if now != nil {
			u.first[ch.rowKey] = now
		}
	}
	switch {
	case ch.old == nil:
		return u.create(ctx, ch, now, entry)
	case ch.new == nil:
		return u.delete(ctx, ch, now)
	}
	return u.update(ctx, ch, now)
}

// create undoes that a row was made.
func (u *undo) create(ctx context.Context, ch change, now values, entry int) error {
	if now == nil {
		return nil
	}
	for _, f := range rowFields[ch.kind] {
		if string(now[f.name]) != string(ch.new[f.name]) {
			u.keepAll(ch, now)
			return nil
		}
	}
	id, _ := strconv.Atoi(ch.id)
	if ch.kind == accountRow {
		var contact sql.NullTime
		if json.Unmarshal(now["LastContactAt"], &contact) == nil && contact.Valid {
			u.onHosts = append(u.onHosts, entry)
			return nil
		}
	}
	// the database would delete what others built on it
	used := touched{}
	switch ch.kind {
	case keyRow:
		used = touched{keyTags: []int{id}, keyRules: []int{id}}
	case accountRow:
		used = touched{accountTags: []int{id}, accountRules: []int{id}}
	}
	if others, err := used.read(ctx, u.idb); err != nil {
		return err
	} else if len(others) > 0 {
		u.keepAll(ch, now)
		return nil
	}
	model, err := modelOf(ch.rowKey, now)
	if err != nil {
		return err
	}
	_, err = u.idb.NewDelete().Model(model).WherePK().Exec(ctx)
	return err
}

// delete undoes that a row was deleted.
func (u *undo) delete(ctx context.Context, ch change, now values) error {
	if now != nil {
		for _, f := range rowFields[ch.kind] {
			if string(now[f.name]) != string(ch.old[f.name]) {
				u.keep(ch, f, now)
			}
		}
		return nil
	}
	model, err := modelOf(ch.rowKey, ch.old)
	if err != nil {
		return err
	}
	if ok, err := fits(ctx, u.idb, model); err != nil {
		return err
	} else if !ok {
		u.keepAll(ch, nil)
		return nil
	}
	_, err = u.idb.NewInsert().Model(model).Exec(ctx)
	return err
}

// update undoes that fields of a row changed.
func (u *undo) update(ctx context.Context, ch change, now values) error {
	if now == nil {
		u.keepAll(ch, nil)
		return nil
	}
	restored := values{}
	for _, f := range rowFields[ch.kind] {
		switch after := ch.new[f.name]; {
		case after == nil || string(now[f.name]) == string(ch.old[f.name]):
		case string(now[f.name]) == string(after):
			restored[f.name] = ch.old[f.name]
		default:
			u.keep(ch, f, now)
		}
	}
	if len(restored) == 0 {
		return nil
	}
	moves := slices.ContainsFunc(addressFields, func(f string) bool { return restored[f] != nil })
	if restored[secretField] != nil && ch.old[serialField] != nil {
		restored[serialField] = ch.old[serialField]
	}
	for field, value := range now {
		if restored[field] == nil {
			restored[field] = value
		}
	}
	// others may have moved it too, then nothing is known of where it is now
	back := moves && ch.old[cacheField] != nil && !slices.ContainsFunc(addressFields, func(f string) bool { return string(restored[f]) != string(ch.old[f]) })
	if back {
		restored[cacheField] = ch.old[cacheField]
	}
	model, err := modelOf(ch.rowKey, restored)
	if err != nil {
		return err
	}
	if account, ok := model.(*db.AccountModel); ok && moves && !back {
		stored, err := modelOf(ch.rowKey, now)
		if err != nil {
			return err
		}
		account.ConnectorCache = movedCache(*stored.(*db.AccountModel), *account)
	}
	if ok, err := fits(ctx, u.idb, model); err != nil {
		return err
	} else if !ok {
		u.keepAll(ch, now)
		return nil
	}
	_, err = u.idb.NewUpdate().Model(model).WherePK().Exec(ctx)
	return err
}

// modelOf is the row with v, or only its key.
func modelOf(key rowKey, v values) (any, error) {
	owner, tag, _ := strings.Cut(key.id, "/")
	id, _ := strconv.Atoi(owner)
	var model any
	switch key.kind {
	case keyRow:
		model = &db.PublicKeyModel{ID: id}
	case accountRow:
		model = &db.AccountModel{ID: id}
	case tagRow:
		model = &db.TagModel{Name: key.id}
	case keyTagRow:
		model = &db.PublicKeyTagModel{PublicKeyId: id, Tag: tag}
	case accountTagRow:
		model = &db.AccountTagModel{AccountId: id, Tag: tag}
	case ruleRow:
		model = &db.RuleModel{ID: id}
	case deviceRow:
		model = &db.DeviceModel{ID: id}
	default:
		return nil, errors.New("unknown kind of change: " + key.kind)
	}
	if v == nil {
		return model, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return model, json.Unmarshal(raw, model)
}

// readRow reads a row, nil if it is not there.
func readRow(ctx context.Context, idb bun.IDB, key rowKey) (values, error) {
	model, err := modelOf(key, nil)
	if err != nil {
		return nil, err
	}
	err = idb.NewSelect().Model(model).WherePK().Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return valuesOf(model)
}

// fits tells whether the row can be stored next to the others.
func fits(ctx context.Context, idb bun.IDB, model any) (bool, error) {
	exists := func(model any, id int) (bool, error) {
		return idb.NewSelect().Model(model).Where("id = ?", id).Exists(ctx)
	}
	switch m := model.(type) {
	case *db.AccountModel:
		taken, err := idb.NewSelect().Model((*db.AccountModel)(nil)).Where("username = ?", m.Username).
			Where("host = ?", m.Host).Where("port = ?", m.Port).Where("id <> ?", m.ID).Exists(ctx)
		return !taken, err
	case *db.PublicKeyTagModel:
		return exists((*db.PublicKeyModel)(nil), m.PublicKeyId)
	case *db.AccountTagModel:
		return exists((*db.AccountModel)(nil), m.AccountId)
	case *db.RuleModel:
		if m.PublicKeyId.Valid {
			if ok, err := exists((*db.PublicKeyModel)(nil), int(m.PublicKeyId.Int64)); !ok {
				return false, err
			}
		}
		if m.AccountId.Valid {
			if ok, err := exists((*db.AccountModel)(nil), int(m.AccountId.Int64)); !ok {
				return false, err
			}
		}
		rule := modelToClientRule(*m)
		rules, err := listRules(ctx, idb)
		return !slices.ContainsFunc(rules, func(r api.Rule) bool { return r.Id != rule.Id && r.SameTarget(rule) }), err
	case *db.DeviceModel:
		if !m.IsActive {
			return true, nil
		}
		err := deviceTaken(ctx, idb, *m)
		if _, taken := errors.AsType[*i18n.LocalizedError](err); taken {
			return false, nil
		}
		return err == nil, err
	}
	return true, nil
}
