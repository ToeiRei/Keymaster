// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package tags is the tags and rules pages and the "Change tags" action of
// the key and account lists.
package tags

import (
	"context"
	"slices"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// IDs of the change editor's fields.
const (
	AddID    = "tags_change_add"
	RemoveID = "tags_change_remove"
)

// Change is the action that adds and removes tags on the selected records
// in one transaction, see ChangeKeyTags of [client.Client]. meta has the tags to
// offer, tagsOf a record's tags as the list loaded them, save the call
// that changes them.
func Change[R any](id string, meta *Meta, tagsOf func(R) []string,
	save func(ctx context.Context, rs []R, add, remove []string) error) crud.Action[R] {
	return crud.Action[R]{ID: id, Label: i18n.T("tags.change.btn"), Icon: stage.IconTag, Many: true, Editor: func(rs []R) *crud.Editor {
		var add, remove []string
		var have []string
		for _, r := range rs {
			have = append(have, tagsOf(r)...)
		}
		slices.Sort(have)
		have = slices.Compact(have)
		return &crud.Editor{
			Title: i18n.T("tags.change.btn"),
			Form: form.New(
				form.Note(func() string { return i18n.T("crud.selected_count", len(rs)) }),
				form.NewChoices(AddID, i18n.T("tags.change.add_label"), &add, meta.Names).
					New(client.NormalizeTag).Placeholder(i18n.T("tags.form.placeholder")).Colors(meta.Color),
				form.NewChoices(RemoveID, i18n.T("tags.change.remove_label"), &remove, func() []string { return have }).
					Colors(meta.Color),
			),
			Save: func(ctx context.Context) error { return save(ctx, rs, add, remove) },
		}
	}}
}

// Names are the names of tags.
func Names(tags []client.Tag) []string {
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	return names
}
