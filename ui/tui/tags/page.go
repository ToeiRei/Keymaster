// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"context"
	"slices"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type tagData struct {
	Name        string `form:"name"`
	Color       string `form:"color"`
	Description string `form:"description"`
}

// New is the tag list: rename a tag, set its color and description.
func New(cl client.Client) *crud.List[client.Tag, string] {
	list := func(ctx context.Context) ([]client.Tag, error) { return cl.ListTags(ctx) }
	update := func(ctx context.Context, name string, d tagData) (client.Tag, error) {
		err := cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
			// what the form showed: an unchanged field keeps what a merge
			// kept of the other tag
			old, err := findTag(ctx, cl, name)
			if err != nil {
				return err
			}
			if d.Name != name {
				if err := cl.RenameTag(ctx, name, d.Name); err != nil {
					return err
				}
			}
			merged, err := findTag(ctx, cl, d.Name)
			if err != nil {
				return err
			}
			color, description := merged.Color, merged.Description
			if d.Color != old.Color {
				color = d.Color
			}
			if desc := strings.TrimSpace(d.Description); desc != old.Description {
				description = desc
			}
			if color == merged.Color && description == merged.Description {
				return nil
			}
			return cl.UpdateTag(ctx, d.Name, color, description)
		})
		return client.Tag{Name: d.Name}, err
	}
	toUpdate := func(t client.Tag) tagData { return tagData{t.Name, t.Color, t.Description} }
	return crud.New(i18n.Text("tags.entity_singular"), i18n.Text("tags.entity_plural"),
		func(t client.Tag) string { return t.Name }, list).
		Columns(tagColumns()...).
		Update(crud.UpdateForm(tagRows, toUpdate, update)).
		Search().
		Groupings(crud.GroupBy(i18n.Text("tags.group_prefix"), func(t client.Tag) []widget.GroupKey {
			p, _ := prefix(t.Name)
			if p == "" {
				return []widget.GroupKey{{Key: "", Title: i18n.Text("tags.no_prefix")}}
			}
			return []widget.GroupKey{{Key: p, Title: i18n.RawText(p)}}
		})).
		ReloadAfterChange()
}

// findTag returns the tag called name; an unknown one has no metadata.
func findTag(ctx context.Context, cl client.Client, name string) (client.Tag, error) {
	all, err := cl.ListTags(ctx)
	if err != nil {
		return client.Tag{}, err
	}
	if i := slices.IndexFunc(all, func(t client.Tag) bool { return t.Name == name }); i >= 0 {
		return all[i], nil
	}
	return client.Tag{Name: name}, nil
}

func tagColumns() []widget.Column[client.Tag] {
	return []widget.Column[client.Tag]{
		cellColumn(widget.TextColumn(i18n.Text("tags.col_name"), 0, func(t client.Tag) string { return t.Name }),
			func(st *theme.Styles, t client.Tag) string {
				return st.ColorChip(client.TagColor(t.Name, t.Color)).Render(t.Name)
			}),
		widget.TextColumn(i18n.Text("tags.col_color"), 14, func(t client.Tag) string { return client.TagColorText(t.Name, t.Color) }),
		widget.CountColumn(i18n.Text("tags.col_keys"), func(t client.Tag) int { return t.PublicKeys }),
		widget.CountColumn(i18n.Text("tags.col_accounts"), func(t client.Tag) int { return t.Accounts }),
		widget.CountColumn(i18n.Text("tags.col_rules"), func(t client.Tag) int { return t.Rules }),
		widget.TextColumn(i18n.Text("tags.col_description"), 0, func(t client.Tag) string { return t.Description }),
	}
}

func tagRows() []form.Part {
	return []form.Part{
		form.NewParsed("name", i18n.Text("tags.form.name_label"), client.NormalizeTag, func(s string) string { return s }).
			Hint(i18n.Text("tags.form.name_hint")).Required(),
		form.NewParsed("color", i18n.Text("tags.form.color_label"), client.ParseTagColor, func(s string) string { return s }).
			Placeholder(i18n.Text("tags.form.color_placeholder")).
			Hint(i18n.Text("tags.form.color_hint", strings.Join(client.TagColors, ", "))),
		form.NewText("description", i18n.Text("tags.form.description_label")).
			Placeholder(i18n.Text("tags.form.description_placeholder")),
	}
}
