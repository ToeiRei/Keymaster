// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"slices"
	"strings"

	"github.com/toeirei/keymaster/v2/i18n"
)

// ChangeTags returns have with add added and remove removed, normalized and
// sorted.
func ChangeTags(have, add, remove []string) ([]string, error) {
	tags, err := NormalizeTags(append(slices.Clone(have), add...))
	if err != nil {
		return nil, err
	}
	if remove, err = NormalizeTags(remove); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(tags, func(tag string) bool { return slices.Contains(remove, tag) }), nil
}

// ChangeTagsOf adds and removes tags on the records ids in one transaction.
// current reads every record's tags within it, so changes made meanwhile
// are kept; a record gone meanwhile is skipped. Records whose tags stay the
// same are not written, so they get no audit entry.
func ChangeTagsOf[ID comparable](ctx context.Context, cl Client, ids []ID, add, remove []string,
	current func(context.Context, Client) (map[ID][]string, error),
	set func(context.Context, Client, ID, []string) error) error {
	if both := slices.DeleteFunc(slices.Clone(add), func(tag string) bool { return !slices.Contains(remove, tag) }); len(both) > 0 {
		return i18n.NewError("tags.change.both", strings.Join(both, ", "))
	}
	return cl.WithTransaction(ctx, func(ctx context.Context, cl Client) error {
		have, err := current(ctx, cl)
		if err != nil {
			return err
		}
		for _, id := range ids {
			tags, ok := have[id]
			if !ok {
				continue
			}
			changed, err := ChangeTags(tags, add, remove)
			if err != nil {
				return err
			}
			if slices.Equal(changed, tags) {
				continue
			}
			if err := set(ctx, cl, id, changed); err != nil {
				return err
			}
		}
		return nil
	})
}

// KeyTags are the tags of every key.
func KeyTags(ctx context.Context, cl Client) (map[PublicKeyId][]string, error) {
	keys, err := cl.ListPublicKeys(ctx)
	tags := make(map[PublicKeyId][]string, len(keys))
	for _, k := range keys {
		tags[k.Id] = k.Tags
	}
	return tags, err
}

// AccountTags are the tags of every account.
func AccountTags(ctx context.Context, cl Client) (map[AccountId][]string, error) {
	accounts, err := cl.ListAccounts(ctx)
	tags := make(map[AccountId][]string, len(accounts))
	for _, a := range accounts {
		tags[a.Id] = a.Tags
	}
	return tags, err
}

// ChangeKeyTags adds and removes tags on keys, see [ChangeTagsOf].
func ChangeKeyTags(ctx context.Context, cl Client, ids []PublicKeyId, add, remove []string) error {
	return ChangeTagsOf(ctx, cl, ids, add, remove, KeyTags, func(ctx context.Context, cl Client, id PublicKeyId, tags []string) error {
		return cl.SetPublicKeyTags(ctx, id, tags)
	})
}

// ChangeAccountTags adds and removes tags on accounts, see [ChangeTagsOf].
func ChangeAccountTags(ctx context.Context, cl Client, ids []AccountId, add, remove []string) error {
	return ChangeTagsOf(ctx, cl, ids, add, remove, AccountTags, func(ctx context.Context, cl Client, id AccountId, tags []string) error {
		return cl.SetAccountTags(ctx, id, tags)
	})
}

// FindTag returns the tag called name; an unknown one has no metadata.
func FindTag(ctx context.Context, cl Client, name string) (Tag, error) {
	all, err := cl.ListTags(ctx)
	if err != nil {
		return Tag{}, err
	}
	if i := slices.IndexFunc(all, func(t Tag) bool { return t.Name == name }); i >= 0 {
		return all[i], nil
	}
	return Tag{Name: name}, nil
}

// EditTag renames the tag called name to t.Name, which merges it into an
// existing tag of that name, and sets color and description, in one
// transaction. A field t leaves as the tag had it keeps what the merge kept.
func EditTag(ctx context.Context, cl Client, name string, t Tag) error {
	return cl.WithTransaction(ctx, func(ctx context.Context, cl Client) error {
		old, err := FindTag(ctx, cl, name)
		if err != nil {
			return err
		}
		if t.Name != name {
			if err := cl.RenameTag(ctx, name, t.Name); err != nil {
				return err
			}
		}
		merged, err := FindTag(ctx, cl, t.Name)
		if err != nil {
			return err
		}
		color, description := merged.Color, merged.Description
		if t.Color != old.Color {
			color = t.Color
		}
		if desc := strings.TrimSpace(t.Description); desc != old.Description {
			description = desc
		}
		if color == merged.Color && description == merged.Description {
			return nil
		}
		return cl.UpdateTag(ctx, t.Name, color, description)
	})
}

// MergeTags renames the tags others to keep, all or none, so their keys,
// accounts and rules get keep.
func MergeTags(ctx context.Context, cl Client, others []string, keep string) error {
	return cl.WithTransaction(ctx, func(ctx context.Context, cl Client) error {
		for _, o := range others {
			if err := cl.RenameTag(ctx, o, keep); err != nil {
				return err
			}
		}
		return nil
	})
}

// Uses is how often the tag is in use.
func (t Tag) Uses() int { return t.PublicKeys + t.Accounts + t.Rules }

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
