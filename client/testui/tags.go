// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package testui

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// --- Tags & Rules ---

// SetPublicKeyTags implements [client.Client].
func (c *Client) SetPublicKeyTags(ctx context.Context, id client.PublicKeyId, tags []string) error {
	tags, err := client.NormalizeTags(tags)
	if err != nil {
		return err
	}
	k, ok := c.publicKeys[id]
	if !ok {
		return fmt.Errorf("public key with id %v not found", id)
	}
	if slices.Equal(k.Tags, tags) {
		return nil
	}
	_ = c.writeAuditLog("public_key.tags", tagsAudit(int(id), k.Tags, tags))
	k.Tags = nilIfEmpty(tags)
	c.publicKeys[id] = k
	return nil
}

// SetAccountTags implements [client.Client].
func (c *Client) SetAccountTags(ctx context.Context, id client.AccountId, tags []string) error {
	tags, err := client.NormalizeTags(tags)
	if err != nil {
		return err
	}
	a, ok := c.accounts[id]
	if !ok {
		return fmt.Errorf("account with id %v not found", id)
	}
	if slices.Equal(a.Tags, tags) {
		return nil
	}
	_ = c.writeAuditLog("account.tags", tagsAudit(int(id), a.Tags, tags))
	a.Tags = nilIfEmpty(tags)
	c.accounts[id] = a
	return nil
}

// tagsAudit details a tag change as the core does: the added and removed
// tags.
func tagsAudit(id int, old, tags []string) client.AuditLogDetails {
	var added, removed []string
	for _, t := range tags {
		if !slices.Contains(old, t) {
			added = append(added, t)
		}
	}
	for _, t := range old {
		if !slices.Contains(tags, t) {
			removed = append(removed, t)
		}
	}
	return client.AuditLogDetails{
		{Key: "id", Value: fmt.Sprint(id)},
		{Key: "added", Value: strings.Join(added, ", ")},
		{Key: "removed", Value: strings.Join(removed, ", ")},
	}
}

// nilIfEmpty keeps "no tags" nil, as the core reads them.
func nilIfEmpty(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	return tags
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
	for _, k := range c.publicKeys {
		for _, name := range k.Tags {
			tag(name).PublicKeys++
		}
	}
	for _, a := range c.accounts {
		for _, name := range a.Tags {
			tag(name).Accounts++
		}
	}
	for _, r := range c.rules {
		for _, name := range slices.Compact([]string{r.PublicKeyTag, r.AccountTag}) {
			if name != "" {
				tag(name).Rules++
			}
		}
	}
	for name, m := range c.tagMetadata {
		t := tag(name)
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
	if color, err = client.ParseTagColor(color); err != nil {
		return err
	}
	if description, err = client.NormalizeTagDescription(description); err != nil {
		return err
	}
	if old := c.tagMetadata[name]; old.Color == color && old.Description == description {
		return nil
	}
	if color == "" && description == "" {
		delete(c.tagMetadata, name)
	} else {
		c.tagMetadata[name] = client.Tag{Name: name, Color: color, Description: description}
	}
	_ = c.writeAuditLog("tag.update", client.AuditLogDetails{{Key: "name", Value: name}, {Key: "color", Value: color}, {Key: "description", Value: description}})
	return nil
}

func (c *Client) deleteTag(name string) error {
	name, err := client.NormalizeTag(name)
	if err != nil {
		return err
	}
	_, found := c.tagMetadata[name]
	delete(c.tagMetadata, name)
	without := func(tags []string) []string {
		found = found || slices.Contains(tags, name)
		return slices.DeleteFunc(slices.Clone(tags), func(t string) bool { return t == name })
	}
	for id, k := range c.publicKeys {
		k.Tags = without(k.Tags)
		c.publicKeys[id] = k
	}
	for id, a := range c.accounts {
		a.Tags = without(a.Tags)
		c.accounts[id] = a
	}
	var rules []string
	for _, id := range slices.Sorted(maps.Keys(c.rules)) {
		if r := c.rules[id]; r.PublicKeyTag == name || r.AccountTag == name {
			found = true
			delete(c.rules, id)
			rules = append(rules, fmt.Sprint(id))
		}
	}
	if !found {
		return i18n.NewError("errors.client.tag_not_found", name)
	}
	return c.writeAuditLog("tag.delete", client.AuditLogDetails{{Key: "name", Value: name}, {Key: "deletedRules", Value: strings.Join(rules, ", ")}})
}

// RenameTag implements [client.Client].
func (c *Client) RenameTag(ctx context.Context, oldName string, newName string) error {
	oldName, err := client.NormalizeTag(oldName)
	if err != nil {
		return err
	}
	if newName, err = client.NormalizeTag(newName); err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}
	_, used := c.tagMetadata[oldName]
	for _, k := range c.publicKeys {
		used = used || slices.Contains(k.Tags, oldName)
	}
	for _, a := range c.accounts {
		used = used || slices.Contains(a.Tags, oldName)
	}
	for _, r := range c.rules {
		used = used || r.PublicKeyTag == oldName || r.AccountTag == oldName
	}
	if !used {
		return i18n.NewError("errors.client.tag_not_found", oldName)
	}
	rename := func(tags []string) []string {
		if !slices.Contains(tags, oldName) {
			return tags
		}
		out, _ := client.NormalizeTags(append(slices.DeleteFunc(slices.Clone(tags), func(t string) bool { return t == oldName }), newName))
		return out
	}
	for id, k := range c.publicKeys {
		k.Tags = rename(k.Tags)
		c.publicKeys[id] = k
	}
	for id, a := range c.accounts {
		a.Tags = rename(a.Tags)
		c.accounts[id] = a
	}
	var merged []string
	for _, id := range slices.Sorted(maps.Keys(c.rules)) {
		r := c.rules[id]
		if r.PublicKeyTag == oldName {
			r.PublicKeyTag = newName
		}
		if r.AccountTag == oldName {
			r.AccountTag = newName
		}
		c.rules[id] = r
		for _, other := range slices.Sorted(maps.Keys(c.rules)) {
			if o := c.rules[other]; other < id && o.SameTarget(r) {
				if o.ExpiresAt.IsZero() || r.ExpiresAt.IsZero() {
					o.ExpiresAt = time.Time{}
				} else if r.ExpiresAt.After(o.ExpiresAt) {
					o.ExpiresAt = r.ExpiresAt
				}
				c.rules[other] = o
				delete(c.rules, id)
				merged = append(merged, fmt.Sprint(id))
				break
			}
		}
	}
	if old, ok := c.tagMetadata[oldName]; ok {
		meta := c.tagMetadata[newName]
		meta.Name = newName
		meta.Color, meta.Description = cmp.Or(meta.Color, old.Color), cmp.Or(meta.Description, old.Description)
		c.tagMetadata[newName] = meta
		delete(c.tagMetadata, oldName)
	}
	_ = c.writeAuditLog("tag.rename", client.AuditLogDetails{
		{Key: "from", Value: oldName}, {Key: "to", Value: newName}, {Key: "mergedRules", Value: strings.Join(merged, ", ")},
	})
	return nil
}

// CreateRule implements [client.Client].
func (c *Client) CreateRule(ctx context.Context, rule client.Rule) (client.Rule, error) {
	rule, err := rule.Normalize()
	if err != nil {
		return client.Rule{}, err
	}
	if rule.PublicKeyId != 0 {
		if _, ok := c.publicKeys[rule.PublicKeyId]; !ok {
			return client.Rule{}, fmt.Errorf("public key with id %v not found", rule.PublicKeyId)
		}
	}
	if rule.AccountId != 0 {
		if _, ok := c.accounts[rule.AccountId]; !ok {
			return client.Rule{}, fmt.Errorf("account with id %v not found", rule.AccountId)
		}
	}
	for _, r := range c.rules {
		if r.SameTarget(rule) {
			return client.Rule{}, i18n.NewError("errors.client.rule_exists", r.Id)
		}
	}
	c.ruleIdCounter++
	rule.Id = c.ruleIdCounter
	c.rules[rule.Id] = rule
	_ = c.writeAuditLog("rule.create", ruleAudit(rule))
	return rule, nil
}

// ruleAudit details a rule as the core does.
func ruleAudit(r client.Rule) client.AuditLogDetails {
	details := client.AuditLogDetails{{Key: "id", Value: fmt.Sprint(r.Id)}}
	switch {
	case r.PublicKeyId != 0:
		details = append(details, client.AuditLogDetail{Key: "publicKeyId", Value: fmt.Sprint(r.PublicKeyId)})
	case r.PublicKeyTag != "":
		details = append(details, client.AuditLogDetail{Key: "publicKeyTag", Value: r.PublicKeyTag})
	default:
		details = append(details, client.AuditLogDetail{Key: "allKeys", Value: "true"})
	}
	switch {
	case r.AccountId != 0:
		details = append(details, client.AuditLogDetail{Key: "accountId", Value: fmt.Sprint(r.AccountId)})
	case r.AccountTag != "":
		details = append(details, client.AuditLogDetail{Key: "accountTag", Value: r.AccountTag})
	default:
		details = append(details, client.AuditLogDetail{Key: "allAccounts", Value: "true"})
	}
	return append(details, client.AuditLogDetail{Key: "expiresAt", Value: auditTime(r.ExpiresAt)})
}

// auditTime writes a time as the bun client does: UTC, or "never".
func auditTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.UTC().Format(time.RFC3339)
}

// ListRules implements [client.Client].
func (c *Client) ListRules(ctx context.Context, expired bool) ([]client.Rule, error) {
	now := time.Now()
	rules := []client.Rule{}
	for _, id := range slices.Sorted(maps.Keys(c.rules)) {
		if r := c.rules[id]; expired || !client.Expired(r.ExpiresAt, now) {
			rules = append(rules, r)
		}
	}
	return rules, nil
}

// UpdateRule implements [client.Client].
func (c *Client) UpdateRule(ctx context.Context, id client.RuleId, expiresAt time.Time) (client.Rule, error) {
	r, ok := c.rules[id]
	if !ok {
		return client.Rule{}, i18n.NewError("errors.client.rule_not_found", id)
	}
	if r.ExpiresAt.Equal(expiresAt) {
		return r, nil
	}
	r.ExpiresAt = expiresAt
	c.rules[id] = r
	_ = c.writeAuditLog("rule.update", ruleAudit(r))
	return r, nil
}

// DeleteRule implements [client.Client].
func (c *Client) DeleteRule(ctx context.Context, id client.RuleId) error {
	r, ok := c.rules[id]
	if !ok {
		return i18n.NewError("errors.client.rule_not_found", id)
	}
	delete(c.rules, id)
	_ = c.writeAuditLog("rule.delete", ruleAudit(r))
	return nil
}
