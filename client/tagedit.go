// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"slices"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/i18n"
)

// FindTag returns the tag called name; an unknown one has no metadata.
func FindTag(ctx context.Context, cl Client, name string) (Tag, error) {
	all, err := cl.ListTags(ctx)
	if err != nil {
		return Tag{}, err
	}
	return api.FindTag(all, name), nil
}

// CreateTag makes a tag that nothing uses yet. A tag exists while something
// uses it or it has a color or a description, so one with neither gets the
// color its name has anyway, see [PinTag].
func CreateTag(ctx context.Context, cl Client, t Tag) error {
	name, err := NormalizeTag(t.Name)
	if err != nil {
		return err
	}
	all, err := cl.ListTags(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(t Tag) bool { return t.Name == name }) {
		return i18n.NewError("errors.client.tag_exists", name)
	}
	t.Name = name
	t = PinTag(t)
	return cl.UpdateTag(ctx, name, t.Color, t.Description)
}

// PinTag is t with what keeps it although nothing uses it.
func PinTag(t Tag) Tag {
	if t.Color == "" && t.Description == "" {
		t.Color = TagColor(t.Name, "")
	}
	return t
}

// DeleteTag takes the tag called name off all keys and accounts and deletes
// the rules that name it: without it they would reach nobody. The rules go
// first, so that nothing gains access if a later step fails; deleting it
// again then does the rest.
func DeleteTag(ctx context.Context, cl Client, name string) error {
	_, release, err := HoldTag(ctx, cl, name)
	if err != nil {
		return err
	}
	defer release()
	rules, err := cl.ListRules(ctx, true)
	if err != nil {
		return err
	}
	var ruleIDs []RuleId
	for _, r := range rules {
		if r.PublicKeyTag == name || r.AccountTag == name {
			ruleIDs = append(ruleIDs, r.Id)
		}
	}
	if len(ruleIDs) > 0 {
		if err := cl.DeleteRules(ctx, ruleIDs...); err != nil {
			return err
		}
	}
	keys, err := cl.ListPublicKeys(ctx)
	if err != nil {
		return err
	}
	var keyIDs []PublicKeyId
	for _, k := range keys {
		if slices.Contains(k.Tags, name) {
			keyIDs = append(keyIDs, k.Id)
		}
	}
	if len(keyIDs) > 0 {
		if err := cl.ChangeKeyTags(ctx, keyIDs, nil, []string{name}); err != nil {
			return err
		}
	}
	accounts, err := cl.ListAccounts(ctx)
	if err != nil {
		return err
	}
	var accountIDs []AccountId
	for _, a := range accounts {
		if slices.Contains(a.Tags, name) {
			accountIDs = append(accountIDs, a.Id)
		}
	}
	if len(accountIDs) > 0 {
		if err := cl.ChangeAccountTags(ctx, accountIDs, nil, []string{name}); err != nil {
			return err
		}
	}
	return cl.UpdateTag(ctx, name, "", "")
}

// LookAlikes are the look-alikes of each tag that has any, see
// [SimilarTags].
func LookAlikes(tags []Tag) map[string][]string {
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	similar := make(map[string][]string, len(tags))
	for _, n := range names {
		if like := SimilarTags(n, names); len(like) > 0 {
			similar[n] = like
		}
	}
	return similar
}
