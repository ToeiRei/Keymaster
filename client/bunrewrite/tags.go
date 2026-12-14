// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite/db"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/uptrace/bun"
)

// tagOwner is the side SetPublicKeyTags or SetAccountTags works on.
type tagOwner struct {
	owner    any    // the owning model, to check the id exists
	model    any    // the tag model, for deletes
	column   string // the owner's id column in the tag table
	action   string // the audit action
	notFound string // the i18n key when the owner is missing
	rows     func(id int, tags []string) any
}

var publicKeyTagOwner = tagOwner{
	(*db.PublicKeyModel)(nil), (*db.PublicKeyTagModel)(nil), "public_key_id", "public_key.tags", "errors.client.public_key_not_found",
	func(id int, tags []string) any {
		rows := make([]db.PublicKeyTagModel, len(tags))
		for i, tag := range tags {
			rows[i] = db.PublicKeyTagModel{PublicKeyId: id, Tag: tag}
		}
		return &rows
	},
}

var accountTagOwner = tagOwner{
	(*db.AccountModel)(nil), (*db.AccountTagModel)(nil), "account_id", "account.tags", "errors.client.account_not_found",
	func(id int, tags []string) any {
		rows := make([]db.AccountTagModel, len(tags))
		for i, tag := range tags {
			rows[i] = db.AccountTagModel{AccountId: id, Tag: tag}
		}
		return &rows
	},
}

// SetPublicKeyTags implements [client.Client].
func (c *Client) SetPublicKeyTags(ctx context.Context, id client.PublicKeyId, tags []string) error {
	return c.setTags(ctx, publicKeyTagOwner, int(id), tags)
}

// SetAccountTags implements [client.Client].
func (c *Client) SetAccountTags(ctx context.Context, id client.AccountId, tags []string) error {
	return c.setTags(ctx, accountTagOwner, int(id), tags)
}

func (c *Client) setTags(ctx context.Context, o tagOwner, id int, tags []string) error {
	want, err := client.NormalizeTags(tags)
	if err != nil {
		return err
	}
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		exists, err := tx.NewSelect().Model(o.owner).Where("id = ?", id).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return i18n.NewError(o.notFound, id)
		}
		var have []string
		if err := tx.NewSelect().Model(o.model).Column("tag").
			Where("? = ?", bun.Ident(o.column), id).Order("tag").Scan(ctx, &have); err != nil {
			return err
		}
		added := slices.DeleteFunc(slices.Clone(want), func(t string) bool { return slices.Contains(have, t) })
		removed := slices.DeleteFunc(slices.Clone(have), func(t string) bool { return slices.Contains(want, t) })
		if len(added) == 0 && len(removed) == 0 {
			return nil
		}
		if len(removed) > 0 {
			if _, err := tx.NewDelete().Model(o.model).Where("? = ?", bun.Ident(o.column), id).
				Where("tag IN (?)", bun.List(removed)).Exec(ctx); err != nil {
				return err
			}
		}
		if len(added) > 0 {
			if _, err := tx.NewInsert().Model(o.rows(id, added)).Exec(ctx); err != nil {
				return err
			}
		}
		return c.writeAuditLog(ctx, tx, o.action, client.AuditLogDetails{
			{Key: "id", Value: strconv.Itoa(id)},
			{Key: "added", Value: strings.Join(added, ", ")},
			{Key: "removed", Value: strings.Join(removed, ", ")},
		})
	})
}

// ListTags implements [client.Client].
func (c *Client) ListTags(ctx context.Context) ([]client.Tag, error) {
	tags := map[string]*client.Tag{}
	tag := func(name string) *client.Tag {
		if tags[name] == nil {
			tags[name] = &client.Tag{Name: name}
		}
		return tags[name]
	}

	var keyTags []db.PublicKeyTagModel
	if err := c.bun.NewSelect().Model(&keyTags).Scan(ctx); err != nil {
		return nil, err
	}
	for _, t := range keyTags {
		tag(t.Tag).PublicKeys++
	}
	var accountTags []db.AccountTagModel
	if err := c.bun.NewSelect().Model(&accountTags).Scan(ctx); err != nil {
		return nil, err
	}
	for _, t := range accountTags {
		tag(t.Tag).Accounts++
	}
	rules, err := listRules(ctx, c.bun)
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		for _, name := range slices.Compact([]string{r.PublicKeyTag, r.AccountTag}) {
			if name != "" {
				tag(name).Rules++
			}
		}
	}
	var metadata []db.TagModel
	if err := c.bun.NewSelect().Model(&metadata).Scan(ctx); err != nil {
		return nil, err
	}
	for _, m := range metadata {
		t := tag(m.Name)
		t.Color, t.Description = m.Color, m.Description
	}

	out := make([]client.Tag, 0, len(tags))
	for _, name := range slices.Sorted(maps.Keys(tags)) {
		out = append(out, *tags[name])
	}
	return out, nil
}

// UpdateTag implements [client.Client].
func (c *Client) UpdateTag(ctx context.Context, name string, color string, description string) error {
	name, err := client.NormalizeTag(name)
	if err != nil {
		return err
	}
	color, err = client.ParseTagColor(color)
	if err != nil {
		return err
	}
	if description, err = client.NormalizeTagDescription(description); err != nil {
		return err
	}
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		old := db.TagModel{Name: name}
		err := tx.NewSelect().Model(&old).WherePK().Scan(ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if old.Color == color && old.Description == description {
			return nil
		}
		if err := putTagMetadata(ctx, tx, db.TagModel{Name: name, Color: color, Description: description}); err != nil {
			return err
		}
		return c.writeAuditLog(ctx, tx, "tag.update", client.AuditLogDetails{
			{Key: "name", Value: name},
			{Key: "color", Value: color},
			{Key: "description", Value: description},
		})
	})
}

// putTagMetadata replaces the metadata of a tag, removing it when empty.
func putTagMetadata(ctx context.Context, idb bun.IDB, m db.TagModel) error {
	if _, err := idb.NewDelete().Model((*db.TagModel)(nil)).Where("name = ?", m.Name).Exec(ctx); err != nil {
		return err
	}
	if m.Color == "" && m.Description == "" {
		return nil
	}
	_, err := idb.NewInsert().Model(&m).Exec(ctx)
	return err
}

// RenameTag implements [client.Client].
func (c *Client) RenameTag(ctx context.Context, oldName string, newName string) error {
	oldName, err := client.NormalizeTag(oldName)
	if err != nil {
		return err
	}
	newName, err = client.NormalizeTag(newName)
	if err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}
	return c.runInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		used := false
		for _, side := range []struct {
			model  any
			column string
		}{
			{(*db.PublicKeyTagModel)(nil), "public_key_id"},
			{(*db.AccountTagModel)(nil), "account_id"},
		} {
			var withOld, withNew []int
			if err := tx.NewSelect().Model(side.model).Column(side.column).Where("tag = ?", oldName).Scan(ctx, &withOld); err != nil {
				return err
			}
			if len(withOld) == 0 {
				continue
			}
			used = true
			if err := tx.NewSelect().Model(side.model).Column(side.column).Where("tag = ?", newName).Scan(ctx, &withNew); err != nil {
				return err
			}
			// owners with both tags keep the new one only
			if both := slices.DeleteFunc(withOld, func(id int) bool { return !slices.Contains(withNew, id) }); len(both) > 0 {
				if _, err := tx.NewDelete().Model(side.model).Where("tag = ?", oldName).
					Where("? IN (?)", bun.Ident(side.column), bun.List(both)).Exec(ctx); err != nil {
					return err
				}
			}
			if _, err := tx.NewUpdate().Model(side.model).Set("tag = ?", newName).Where("tag = ?", oldName).Exec(ctx); err != nil {
				return err
			}
		}

		merged, usedByRules, err := renameRuleTags(ctx, tx, oldName, newName)
		if err != nil {
			return err
		}

		var metadata []db.TagModel
		if err := tx.NewSelect().Model(&metadata).Where("name IN (?)", bun.List([]string{oldName, newName})).Scan(ctx); err != nil {
			return err
		}
		if !used && !usedByRules && !slices.ContainsFunc(metadata, func(m db.TagModel) bool { return m.Name == oldName }) {
			return i18n.NewError("errors.client.tag_not_found", oldName)
		}
		combined := db.TagModel{Name: newName}
		for _, m := range metadata {
			if m.Name == newName {
				combined.Color, combined.Description = cmp.Or(m.Color, combined.Color), cmp.Or(m.Description, combined.Description)
			} else {
				combined.Color, combined.Description = cmp.Or(combined.Color, m.Color), cmp.Or(combined.Description, m.Description)
			}
		}
		if err := putTagMetadata(ctx, tx, db.TagModel{Name: oldName}); err != nil {
			return err
		}
		if err := putTagMetadata(ctx, tx, combined); err != nil {
			return err
		}

		return c.writeAuditLog(ctx, tx, "tag.rename", client.AuditLogDetails{
			{Key: "from", Value: oldName},
			{Key: "to", Value: newName},
			{Key: "mergedRules", Value: auditIds(merged)},
		})
	})
}

// renameRuleTags renames a tag in the rules and merges the rules that now
// duplicate another (see mergeRules). It returns the deleted rules and whether
// any rule used the tag.
func renameRuleTags(ctx context.Context, tx bun.Tx, oldName, newName string) ([]client.RuleId, bool, error) {
	used := false
	for _, column := range []string{"public_key_tag", "account_tag"} {
		res, err := tx.NewUpdate().Model((*db.RuleModel)(nil)).Set("? = ?", bun.Ident(column), newName).
			Where("? = ?", bun.Ident(column), oldName).Exec(ctx)
		if err != nil {
			return nil, false, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, false, err
		} else if n > 0 {
			used = true
		}
	}
	rules, err := listRules(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	extended, dropped := mergeRules(rules)
	for _, r := range extended {
		if _, err := tx.NewUpdate().Model((*db.RuleModel)(nil)).Set("expires_at = ?", nullTime(r.ExpiresAt)).
			Where("id = ?", int(r.Id)).Exec(ctx); err != nil {
			return nil, false, err
		}
	}
	if len(dropped) > 0 {
		if _, err := tx.NewDelete().Model((*db.RuleModel)(nil)).Where("id IN (?)", bun.List(dropped)).Exec(ctx); err != nil {
			return nil, false, err
		}
	}
	return dropped, used, nil
}

// mergeRules merges rules for the same keys and accounts into the one with
// the lowest id, which keeps the latest expiry. It returns the kept rules
// whose expiry changed and the ids of the others, in id order.
func mergeRules(rules []client.Rule) ([]client.Rule, []client.RuleId) {
	rules = slices.SortedFunc(slices.Values(rules), func(a, b client.Rule) int { return cmp.Compare(a.Id, b.Id) })
	var extended []client.Rule
	var dropped []client.RuleId
	for i, keep := range rules {
		if slices.Contains(dropped, keep.Id) {
			continue
		}
		expiry := keep.ExpiresAt
		for _, dup := range rules[i+1:] {
			if keep.SameTarget(dup) && !slices.Contains(dropped, dup.Id) {
				expiry = laterExpiry(expiry, dup.ExpiresAt)
				dropped = append(dropped, dup.Id)
			}
		}
		if !expiry.Equal(keep.ExpiresAt) {
			keep.ExpiresAt = expiry
			extended = append(extended, keep)
		}
	}
	slices.Sort(dropped)
	return extended, dropped
}
