// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// auto is what the color column shows, and the form accepts, for the
// calculated color.
const auto = "auto"

type tagData struct {
	Name        string `form:"name"`
	Color       string `form:"color"`
	Description string `form:"description"`
}

// New is the tag list: rename a tag, set its color and description.
func New(cl client.Client) *crud.List[client.Tag, string] {
	list := func(ctx context.Context) ([]client.Tag, error) { return cl.ListTags(ctx) }
	update := func(ctx context.Context, name string, d tagData) (t client.Tag, err error) {
		err = cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
			// the metadata as the form showed it: unchanged, it must not
			// overwrite what a merge keeps of the other tag
			all, err := cl.ListTags(ctx)
			if err != nil {
				return err
			}
			old := client.Tag{Name: name}
			if i := slices.IndexFunc(all, func(t client.Tag) bool { return t.Name == name }); i >= 0 {
				old = all[i]
			}
			if d.Name != name {
				if err := cl.RenameTag(ctx, name, d.Name); err != nil {
					return err
				}
			}
			description := strings.TrimSpace(d.Description)
			if d.Color == old.Color && description == old.Description {
				return nil
			}
			return cl.UpdateTag(ctx, d.Name, d.Color, description)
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

// ColorText is a tag's color for a table cell: the chosen one, or "auto:"
// and the calculated one.
func ColorText(t client.Tag) string {
	if t.Color != "" {
		return t.Color
	}
	return auto + ":" + client.TagColor(t.Name, "")
}

func tagColumns() []widget.Column[client.Tag] {
	text := func(title string, width int, value func(client.Tag) string) widget.Column[client.Tag] {
		return widget.Column[client.Tag]{i18n.Text(title), width, value, widget.CompareText(value)}
	}
	count := func(title string, n func(client.Tag) int) widget.Column[client.Tag] {
		return widget.Column[client.Tag]{i18n.Text(title), 0, func(t client.Tag) string { return fmt.Sprint(n(t)) }, widget.CompareBy(n)}
	}
	return []widget.Column[client.Tag]{
		text("tags.col_name", 0, func(t client.Tag) string { return t.Name }),
		text("tags.col_color", 14, ColorText),
		count("tags.col_keys", func(t client.Tag) int { return t.PublicKeys }),
		count("tags.col_accounts", func(t client.Tag) int { return t.Accounts }),
		count("tags.col_rules", func(t client.Tag) int { return t.Rules }),
		text("tags.col_description", 0, func(t client.Tag) string { return t.Description }),
	}
}

// parseColor is [client.ParseTagColor], also taking "auto" for the
// calculated color.
func parseColor(s string) (string, error) {
	if strings.EqualFold(strings.TrimSpace(s), auto) {
		return "", nil
	}
	return client.ParseTagColor(s)
}

func tagRows() []form.Part {
	return []form.Part{
		form.NewParsed("name", i18n.Text("tags.form.name_label"), client.NormalizeTag, func(s string) string { return s }).
			Hint(i18n.Text("tags.form.name_hint")).Required(),
		form.NewParsed("color", i18n.Text("tags.form.color_label"), parseColor, func(s string) string { return s }).
			Placeholder(i18n.Text("tags.form.color_placeholder")).
			Hint(i18n.Text("tags.form.color_hint", strings.Join(client.TagColors, ", "))),
		form.NewText("description", i18n.Text("tags.form.description_label")).
			Placeholder(i18n.Text("tags.form.description_placeholder")),
	}
}
