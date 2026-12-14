// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
)

func modelToClientRule(m db.RuleModel) client.Rule {
	r := client.Rule{
		Id:           client.RuleId(m.ID),
		PublicKeyId:  client.PublicKeyId(m.PublicKeyId.Int64),
		PublicKeyTag: m.PublicKeyTag,
		AccountId:    client.AccountId(m.AccountId.Int64),
		AccountTag:   m.AccountTag,
	}
	if m.ExpiresAt.Valid {
		r.ExpiresAt = m.ExpiresAt.Time
	}
	return r
}

func clientRuleToModel(r client.Rule) db.RuleModel {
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
func listRules(ctx context.Context, idb bun.IDB) ([]client.Rule, error) {
	var models []db.RuleModel
	if err := idb.NewSelect().Model(&models).Order("id").Scan(ctx); err != nil {
		return nil, err
	}
	rules := make([]client.Rule, len(models))
	for i, m := range models {
		rules[i] = modelToClientRule(m)
	}
	return rules, nil
}

// whereAllAccounts narrows a rule query to the rules for all accounts.
func whereAllAccounts(q *bun.SelectQuery) *bun.SelectQuery {
	return q.Where("account_id IS NULL").Where("account_tag = ''")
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
func ruleAudit(r client.Rule) client.AuditLogDetails {
	details := client.AuditLogDetails{{Key: "id", Value: strconv.Itoa(int(r.Id))}}
	switch {
	case r.PublicKeyId != 0:
		details = append(details, client.AuditLogDetail{Key: "publicKeyId", Value: strconv.Itoa(int(r.PublicKeyId))})
	case r.PublicKeyTag != "":
		details = append(details, client.AuditLogDetail{Key: "publicKeyTag", Value: r.PublicKeyTag})
	default:
		details = append(details, client.AuditLogDetail{Key: "allKeys", Value: "true"})
	}
	switch {
	case r.AccountId != 0:
		details = append(details, client.AuditLogDetail{Key: "accountId", Value: strconv.Itoa(int(r.AccountId))})
	case r.AccountTag != "":
		details = append(details, client.AuditLogDetail{Key: "accountTag", Value: r.AccountTag})
	default:
		details = append(details, client.AuditLogDetail{Key: "allAccounts", Value: "true"})
	}
	return append(details, client.AuditLogDetail{Key: "expiresAt", Value: auditTime(r.ExpiresAt)})
}

// CreateRule implements [client.Client].
func (c *Client) CreateRule(ctx context.Context, rule client.Rule) (client.Rule, error) {
	rule, err := rule.Normalize()
	if err != nil {
		return client.Rule{}, err
	}
	rule.Id = 0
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
		rule.Id = client.RuleId(model.ID)
		return c.writeAuditLog(ctx, tx, "rule.create", ruleAudit(rule))
	})
	if err != nil {
		return client.Rule{}, err
	}
	return rule, nil
}

// ListRules implements [client.Client].
func (c *Client) ListRules(ctx context.Context, expired bool) ([]client.Rule, error) {
	rules, err := listRules(ctx, c.bun)
	if err != nil || expired {
		return rules, err
	}
	now := time.Now()
	return slices.DeleteFunc(rules, func(r client.Rule) bool { return client.Expired(r.ExpiresAt, now) }), nil
}

// getRule reads one rule.
func getRule(ctx context.Context, idb bun.IDB, id client.RuleId) (client.Rule, error) {
	model := db.RuleModel{ID: int(id)}
	err := idb.NewSelect().Model(&model).WherePK().Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return client.Rule{}, i18n.NewError("errors.client.rule_not_found", id)
	}
	if err != nil {
		return client.Rule{}, err
	}
	return modelToClientRule(model), nil
}

// UpdateRule implements [client.Client].
func (c *Client) UpdateRule(ctx context.Context, id client.RuleId, expiresAt time.Time) (client.Rule, error) {
	var rule client.Rule
	err := c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		var err error
		if rule, err = getRule(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model((*db.RuleModel)(nil)).Set("expires_at = ?", nullTime(expiresAt)).
			Where("id = ?", int(id)).Exec(ctx); err != nil {
			return err
		}
		rule.ExpiresAt = expiresAt
		return c.writeAuditLog(ctx, tx, "rule.update", ruleAudit(rule))
	})
	if err != nil {
		return client.Rule{}, err
	}
	return rule, nil
}

// DeleteRule implements [client.Client].
func (c *Client) DeleteRule(ctx context.Context, id client.RuleId) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		rule, err := getRule(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*db.RuleModel)(nil)).Where("id = ?", int(id)).Exec(ctx); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, tx, "rule.delete", ruleAudit(rule))
	})
}

// SetPublicKeyAllAccounts implements [client.Client].
func (c *Client) SetPublicKeyAllAccounts(ctx context.Context, id client.PublicKeyId, on bool) error {
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if exists, err := tx.NewSelect().Model((*db.PublicKeyModel)(nil)).Where("id = ?", int(id)).Exists(ctx); err != nil {
			return err
		} else if !exists {
			return i18n.NewError("errors.client.public_key_not_found", id)
		}
		var models []db.RuleModel
		if err := tx.NewSelect().Model(&models).Where("public_key_id = ?", int(id)).
			Apply(whereAllAccounts).Order("id").Scan(ctx); err != nil {
			return err
		}
		switch {
		case on && len(models) == 0:
			rule := client.Rule{PublicKeyId: id}
			model := clientRuleToModel(rule)
			if _, err := tx.NewInsert().Model(&model).Exec(ctx); err != nil {
				return err
			}
			rule.Id = client.RuleId(model.ID)
			return c.writeAuditLog(ctx, tx, "rule.create", ruleAudit(rule))
		case on:
			// a rule that may expire becomes one that does not
			if slices.ContainsFunc(models, func(m db.RuleModel) bool { return !m.ExpiresAt.Valid }) {
				return nil
			}
			rule := modelToClientRule(models[0])
			rule.ExpiresAt = time.Time{}
			if _, err := tx.NewUpdate().Model((*db.RuleModel)(nil)).Set("expires_at = NULL").
				Where("id = ?", int(rule.Id)).Exec(ctx); err != nil {
				return err
			}
			return c.writeAuditLog(ctx, tx, "rule.update", ruleAudit(rule))
		}
		for _, m := range models {
			if _, err := tx.NewDelete().Model((*db.RuleModel)(nil)).Where("id = ?", m.ID).Exec(ctx); err != nil {
				return err
			}
			if err := c.writeAuditLog(ctx, tx, "rule.delete", ruleAudit(modelToClientRule(m))); err != nil {
				return err
			}
		}
		return nil
	})
}

// deleteRulesOf deletes the rules naming one of ids in column (public_key_id
// or account_id) and returns their ids, for the audit entry of the delete.
func deleteRulesOf[T ~int](ctx context.Context, tx bun.Tx, column string, ids []T) ([]client.RuleId, error) {
	var rules []client.RuleId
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
