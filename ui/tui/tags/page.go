// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"context"
	"slices"
	"strings"
	"sync"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

type tagData struct {
	Name        string `form:"name"`
	Color       string `form:"color"`
	Description string `form:"description"`
}

// lookalikes holds the look-alikes of each tag, as the list last loaded
// them; see [client.SimilarTags].
type lookalikes struct {
	mu      sync.Mutex
	similar map[string][]string
}

func (l *lookalikes) set(ts []client.Tag) {
	names := make([]string, len(ts))
	for i, t := range ts {
		names[i] = t.Name
	}
	similar := make(map[string][]string, len(ts))
	for _, n := range names {
		if like := client.SimilarTags(n, names); len(like) > 0 {
			similar[n] = like
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.similar = similar
}

func (l *lookalikes) of(name string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.similar[name]
}

// New is the tag list: rename a tag, set its color and description, find
// look-alike tags and merge them.
func New(cl client.Client) *crud.List[client.Tag, string] {
	var like lookalikes
	list := func(ctx context.Context) ([]client.Tag, error) {
		ts, err := cl.ListTags(ctx)
		like.set(ts)
		return ts, err
	}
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
		Columns(tagColumns(&like)...).
		Update(crud.UpdateForm(tagRows, toUpdate, update)).
		Multi().
		Actions(crud.Many(i18n.Text("tags.merge"), key.Binding{}, func(c *kit.Ctx, ts []client.Tag) tea.Cmd { return merge(c, cl, ts) })).
		Filters(crud.FlagFilter(i18n.Text("tags.filter_similar"), func(t client.Tag) bool { return len(like.of(t.Name)) > 0 })).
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

func tagColumns(like *lookalikes) []widget.Column[client.Tag] {
	return []widget.Column[client.Tag]{
		nameColumn(),
		widget.TextColumn(i18n.Text("tags.col_color"), layout.Fit(), func(t client.Tag) string { return client.TagColorText(t.Name, t.Color) }),
		keysColumn(), accountsColumn(), rulesColumn(),
		widget.TextColumn(i18n.Text("tags.col_similar"), widget.AutoWidth(), func(t client.Tag) string { return strings.Join(like.of(t.Name), ", ") }),
		widget.TextColumn(i18n.Text("tags.col_description"), widget.AutoWidth(), func(t client.Tag) string { return t.Description }),
	}
}

func nameColumn() widget.Column[client.Tag] {
	return cellColumn(widget.TextColumn(i18n.Text("tags.col_name"), widget.AutoWidth(), func(t client.Tag) string { return t.Name }),
		func(st *theme.Styles, t client.Tag) string {
			return st.ColorChip(client.TagColor(t.Name, t.Color)).Render(t.Name)
		})
}

func keysColumn() widget.Column[client.Tag] {
	return widget.CountColumn(i18n.Text("tags.col_keys"), func(t client.Tag) int { return t.PublicKeys })
}

func accountsColumn() widget.Column[client.Tag] {
	return widget.CountColumn(i18n.Text("tags.col_accounts"), func(t client.Tag) int { return t.Accounts })
}

func rulesColumn() widget.Column[client.Tag] {
	return widget.CountColumn(i18n.Text("tags.col_rules"), func(t client.Tag) int { return t.Rules })
}

// uses is how often a tag is in use.
func uses(t client.Tag) int { return t.PublicKeys + t.Accounts + t.Rules }

// merge asks which of ts to keep, the most used first, and renames the
// others to it in one transaction, so their keys, accounts and rules get
// the kept tag.
func merge(c *kit.Ctx, cl client.Client, ts []client.Tag) tea.Cmd {
	if len(ts) < 2 {
		message.Open(c, message.Info, i18n.Text("tags.merge_need_two"), nil)
		return nil
	}
	ts = slices.Clone(ts)
	slices.SortStableFunc(ts, func(a, b client.Tag) int { return uses(b) - uses(a) })
	choose.New(i18n.Text("tags.merge_into"), ts, func(t client.Tag) string { return t.Name }).
		Columns(nameColumn(), keysColumn(), accountsColumn(), rulesColumn()).
		Open(c, func(keep client.Tag) tea.Cmd {
			var others []string
			for _, t := range ts {
				if t.Name != keep.Name {
					others = append(others, t.Name)
				}
			}
			choice.Open(c, i18n.Text("tags.merge_confirm", strings.Join(others, ", "), keep.Name),
				choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, ClickOutside: true},
				choice.Choice{Label: i18n.Text("tags.merge"), Do: func() tea.Cmd { return mergeInto(c, cl, others, keep.Name) }},
			)
			return nil
		})
	return nil
}

// mergeInto renames the tags others to keep, all or none.
func mergeInto(c *kit.Ctx, cl client.Client, others []string, keep string) tea.Cmd {
	work := func(ctx context.Context, _ progress.Report) error {
		return cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
			for _, o := range others {
				if err := cl.RenameTag(ctx, o, keep); err != nil {
					return err
				}
			}
			return nil
		})
	}
	progress.New(progress.Spinner, i18n.Text("tags.merging", keep), work).Open(c, func(err error) tea.Cmd {
		if err != nil {
			message.Open(c, message.Error, i18n.Text("tags.merge_failed", err.Error()), nil)
		}
		return crud.Reload(c)
	})
	return nil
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
