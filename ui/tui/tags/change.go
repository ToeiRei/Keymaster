// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file is the "Change tags" action of the key and account lists: one
// popup adds and removes tags on all checked records at once.

package tags

import (
	"context"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// Tagger reads and sets the tags of records R, which ID names.
type Tagger[R any, ID comparable] struct {
	// Id names a record.
	Id func(R) ID
	// Tags are a record's tags as the list loaded them.
	Tags func(R) []string
	// Current reads the tags of every record within the transaction, so a
	// change made since the list loaded is kept.
	Current func(ctx context.Context, cl client.Client) (map[ID][]string, error)
	// Set makes tags the record's tags.
	Set func(ctx context.Context, cl client.Client, id ID, tags []string) error
}

// changeData is what the change form asks for.
type changeData struct {
	Add    []string `form:"add"`
	Remove []string `form:"remove"`
}

// Change is the menu action that adds and removes tags on the records in
// one transaction. Records whose tags stay the same are not written, so
// they get no audit entry. done runs in the list's context afterwards.
func Change[R any, ID comparable](cl client.Client, meta *Meta, t Tagger[R, ID], done func(c *kit.Ctx) tea.Cmd) crud.Action[R] {
	rows := func(_ *kit.Ctx, rs []R) []form.Part {
		have := t.union(rs)
		return []form.Part{
			form.NewLabel(i18n.Text("crud.selected_count", len(rs))),
			LabeledField("add", i18n.Text("tags.change.add_label"), meta),
			LabeledField("remove", i18n.Text("tags.change.remove_label"), meta).
				Suggestions(func() []string { return have }).
				Unmatched(func(string) string { return i18n.T("tags.change.not_on_selection") }),
		}
	}
	save := func(ctx context.Context, rs []R, d changeData) error {
		ids := make([]ID, len(rs))
		for i, r := range rs {
			ids[i] = t.Id(r)
		}
		return client.ChangeTagsOf(ctx, cl, ids, d.Add, d.Remove, t.Current, t.Set)
	}
	return crud.ManyForm(i18n.Text("tags.change.btn"), key.Binding{}, rows, save, done)
}

// union returns the tags any of the records has, sorted.
func (t Tagger[R, ID]) union(rs []R) []string {
	var all []string
	for _, r := range rs {
		all = append(all, t.Tags(r)...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}
