// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
)

func modelToClientRule(m db.RuleModel) api.Rule {
	r := api.Rule{
		Id:           api.RuleId(m.ID),
		PublicKeyId:  api.PublicKeyId(m.PublicKeyId.Int64),
		PublicKeyTag: m.PublicKeyTag,
		AccountId:    api.AccountId(m.AccountId.Int64),
		AccountTag:   m.AccountTag,
	}
	if m.ExpiresAt.Valid {
		r.ExpiresAt = m.ExpiresAt.Time
	}
	return r
}

func clientRuleToModel(r api.Rule) db.RuleModel {
	return db.RuleModel{
		ID:           int(r.Id),
		PublicKeyId:  sql.NullInt64{Int64: int64(r.PublicKeyId), Valid: r.PublicKeyId != 0},
		PublicKeyTag: r.PublicKeyTag,
		AccountId:    sql.NullInt64{Int64: int64(r.AccountId), Valid: r.AccountId != 0},
		AccountTag:   r.AccountTag,
		ExpiresAt:    nullTime(r.ExpiresAt),
	}
}

// listRules reads every rule by id.
func listRules(ctx context.Context, idb bun.IDB) ([]api.Rule, error) {
	var models []db.RuleModel
	if err := idb.NewSelect().Model(&models).Order("id").Scan(ctx); err != nil {
		return nil, err
	}
	rules := make([]api.Rule, len(models))
	for i, m := range models {
		rules[i] = modelToClientRule(m)
	}
	return rules, nil
}

// laterExpiry returns the later of two expiries; zero never expires.
func laterExpiry(a, b time.Time) time.Time {
	if a.IsZero() || b.IsZero() {
		return time.Time{}
	}
	if b.After(a) {
		return b
	}
	return a
}

// ruleAudit describes a rule for the audit log.
func ruleAudit(r api.Rule) api.AuditLogDetails {
	details := api.AuditLogDetails{{Key: "id", Value: strconv.Itoa(int(r.Id))}}
	switch {
	case r.PublicKeyId != 0:
		details = append(details, api.AuditLogDetail{Key: "publicKeyId", Value: strconv.Itoa(int(r.PublicKeyId))})
	case r.PublicKeyTag != "":
		details = append(details, api.AuditLogDetail{Key: "publicKeyTag", Value: r.PublicKeyTag})
	default:
		details = append(details, api.AuditLogDetail{Key: "allKeys", Value: "true"})
	}
	switch {
	case r.AccountId != 0:
		details = append(details, api.AuditLogDetail{Key: "accountId", Value: strconv.Itoa(int(r.AccountId))})
	case r.AccountTag != "":
		details = append(details, api.AuditLogDetail{Key: "accountTag", Value: r.AccountTag})
	default:
		details = append(details, api.AuditLogDetail{Key: "allAccounts", Value: "true"})
	}
	return append(details, api.AuditLogDetail{Key: "expiresAt", Value: auditTime(r.ExpiresAt)})
}

// CreateRule implements [api.Service].
func (c *Core) CreateRule(ctx context.Context, rule api.Rule) (api.Rule, error) {
	rule, err := rule.Normalize()
	if err != nil {
		return api.Rule{}, err
	}
	rule.Id, rule.ExpiresAt = 0, nullTime(rule.ExpiresAt).Time
	err = c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if rule.PublicKeyId != 0 {
			if exists, err := tx.NewSelect().Model((*db.PublicKeyModel)(nil)).Where("id = ?", int(rule.PublicKeyId)).Exists(ctx); err != nil {
				return err
			} else if !exists {
				return i18n.NewError("errors.client.public_key_not_found", rule.PublicKeyId)
			}
		}
		if rule.AccountId != 0 {
			if exists, err := tx.NewSelect().Model((*db.AccountModel)(nil)).Where("id = ?", int(rule.AccountId)).Exists(ctx); err != nil {
				return err
			} else if !exists {
				return i18n.NewError("errors.client.account_not_found", rule.AccountId)
			}
		}
		rules, err := listRules(ctx, tx)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(rules, rule.SameTarget); i >= 0 {
			return i18n.NewError("errors.client.rule_exists", rules[i].Id)
		}
		model := clientRuleToModel(rule)
		if _, err := tx.NewInsert().Model(&model).Exec(ctx); err != nil {
			return err
		}
		rule.Id = api.RuleId(model.ID)
		return c.writeChange(ctx, tx, "rule.create", ruleAudit(rule), watch{touched: touched{rules: []int{model.ID}}})
	})
	if err != nil {
		return api.Rule{}, err
	}
	return rule, nil
}

// ListRules implements [api.Service].
func (c *Core) ListRules(ctx context.Context, expired bool) ([]api.Rule, error) {
	rules, err := listRules(ctx, c.bun)
	if err != nil || expired {
		return rules, err
	}
	now := time.Now()
	return slices.DeleteFunc(rules, func(r api.Rule) bool { return api.Expired(r.ExpiresAt, now) }), nil
}

// getRule reads one rule.
func getRule(ctx context.Context, idb bun.IDB, id api.RuleId) (api.Rule, error) {
	model := db.RuleModel{ID: int(id)}
	err := idb.NewSelect().Model(&model).WherePK().Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return api.Rule{}, i18n.NewError("errors.client.rule_not_found", id)
	}
	if err != nil {
		return api.Rule{}, err
	}
	return modelToClientRule(model), nil
}

// UpdateRule implements [api.Service].
func (c *Core) UpdateRule(ctx context.Context, id api.RuleId, expiresAt time.Time) (api.Rule, error) {
	expiresAt = nullTime(expiresAt).Time // as it is stored
	var rule api.Rule
	err := c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		var err error
		if rule, err = getRule(ctx, tx, id); err != nil {
			return err
		}
		// An unchanged expiry is no update and leaves no audit entry; zero
		// times are equal, so never stays never.
		if rule.ExpiresAt.Equal(expiresAt) {
			return nil
		}
		watched, err := newWatch(ctx, tx, touched{rules: []int{int(id)}})
		if err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model((*db.RuleModel)(nil)).Set("expires_at = ?", nullTime(expiresAt)).
			Where("id = ?", int(id)).Exec(ctx); err != nil {
			return err
		}
		rule.ExpiresAt = expiresAt
		return c.writeChange(ctx, tx, "rule.update", ruleAudit(rule), watched)
	})
	if err != nil {
		return api.Rule{}, err
	}
	return rule, nil
}

// DeleteRule implements [api.Service].
func (c *Core) DeleteRule(ctx context.Context, id api.RuleId) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		rule, err := getRule(ctx, tx, id)
		if err != nil {
			return err
		}
		watched, err := newWatch(ctx, tx, touched{rules: []int{int(id)}})
		if err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*db.RuleModel)(nil)).Where("id = ?", int(id)).Exec(ctx); err != nil {
			return err
		}
		return c.writeChange(ctx, tx, "rule.delete", ruleAudit(rule), watched)
	})
}

// deleteRulesOf deletes the rules naming one of ids in column (public_key_id
// or account_id) and returns their ids, for the audit entry of the delete.
func deleteRulesOf[T ~int](ctx context.Context, tx bun.Tx, column string, ids []T) ([]api.RuleId, error) {
	var rules []api.RuleId
	if err := tx.NewSelect().Model((*db.RuleModel)(nil)).Column("id").
		Where("? IN (?)", bun.Ident(column), bun.List(ids)).Order("id").Scan(ctx, &rules); err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return nil, nil
	}
	_, err := tx.NewDelete().Model((*db.RuleModel)(nil)).Where("id IN (?)", bun.List(rules)).Exec(ctx)
	return rules, err
}
