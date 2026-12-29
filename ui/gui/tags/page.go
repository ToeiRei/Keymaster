// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the tag page's own controls.
const (
	ID      = "tags"
	MergeID = "tags_merge"
	NameID  = "tag_name"
	ColorID = "tag_color"
)

// Page is the tag list: rename a tag, set its color and description, find
// look-alike tags, merge or delete them. Tags come into being by use, so there is
// no create.
type Page struct {
	cl   client.Client
	list *crud.List[client.Tag]

	// the look-alikes of the last load, written off the frame thread
	mu      sync.Mutex
	similar map[string][]string
}

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

// New is the tag page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	p.list = crud.New(ID, i18n.T("tags.entity_singular"), i18n.T("tags.entity_plural"),
		func(t client.Tag) string { return t.Name }, p.load, p.columns()...).
		Groupings(byPrefix()).
		Edit(p.editor).
		Hold(func(ctx context.Context, t client.Tag) (client.Tag, func(), error) {
			return client.HoldTag(ctx, cl, t.Name)
		}).
		Delete(p.delete).
		ConfirmDelete(deleteQuestion).
		Filter(i18n.T("tags.filter_similar"), func(t client.Tag) bool { return len(p.like(t.Name)) > 0 }).
		Action(crud.Action[client.Tag]{ID: MergeID, Label: i18n.T("tags.merge"), Many: true, Do: p.merge})
	return p
}

// View is the page.
func (p *Page) View(w *gg.Window) gg.View { return p.list.View(w) }

// Refresh loads the list again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

func (p *Page) load(ctx context.Context) ([]client.Tag, error) {
	ts, err := p.cl.ListTags(ctx)
	similar := client.LookAlikes(ts)
	p.mu.Lock()
	p.similar = similar
	p.mu.Unlock()
	return ts, err
}

func (p *Page) like(name string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.similar[name]
}

func count(id, title string, n func(client.Tag) int) table.Column[client.Tag] {
	return table.Column[client.Tag]{ID: id, Title: i18n.T(title), Text: func(t client.Tag) string { return strconv.Itoa(n(t)) },
		Compare: func(a, b client.Tag) int { return cmp.Compare(n(a), n(b)) }}
}

func look(t client.Tag) table.Look { return table.Look{Color: client.TagColor(t.Name, t.Color)} }

func (p *Page) columns() []table.Column[client.Tag] {
	return []table.Column[client.Tag]{
		{ID: "name", Title: i18n.T("tags.col_name"), Text: func(t client.Tag) string { return t.Name }, Look: look},
		{ID: "color", Title: i18n.T("tags.col_color"), Text: func(t client.Tag) string { return client.TagColorText(t.Name, t.Color) }, Look: look},
		count("keys", "tags.col_keys", func(t client.Tag) int { return t.PublicKeys }),
		count("accounts", "tags.col_accounts", func(t client.Tag) int { return t.Accounts }),
		count("rules", "tags.col_rules", func(t client.Tag) int { return t.Rules }),
		{ID: "similar", Title: i18n.T("tags.col_similar"), Text: func(t client.Tag) string { return strings.Join(p.like(t.Name), ", ") }},
		{ID: "description", Title: i18n.T("tags.col_description"), Text: func(t client.Tag) string { return t.Description }},
	}
}

func (p *Page) editor(t client.Tag) *crud.Editor {
	d := t
	same := func(s string) string { return s }
	return &crud.Editor{
		Title: i18n.T("crud.btn_edit") + " · " + t.Name,
		Form: form.New(
			form.NewParsed(NameID, i18n.T("tags.form.name_label"), &d.Name, client.NormalizeTag, same).Required(),
			form.Note(func() string { return i18n.T("tags.form.name_hint") }),
			form.NewColor(ColorID, i18n.T("tags.form.color_label"), &d.Color, client.TagColorAuto,
				func() string { return client.TagColor(d.Name, "") }).Normalize(client.ParseTagColor),
			form.NewText("tag_description", i18n.T("tags.form.description_label"), &d.Description).
				Placeholder(i18n.T("tags.form.description_placeholder")),
		),
		Save: func(ctx context.Context) error { return p.cl.EditTag(ctx, t.Name, d) },
	}
}

func names(ts []client.Tag) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Name
	}
	return out
}

func (p *Page) delete(ctx context.Context, ts []client.Tag) error {
	return p.cl.DeleteTags(ctx, names(ts)...)
}

// deleteQuestion names the tags and warns when rules go with them.
func deleteQuestion(ts []client.Tag) string {
	question := "tags.confirm_delete"
	if slices.ContainsFunc(ts, func(t client.Tag) bool { return t.Rules > 0 }) {
		question = "tags.confirm_delete_rules"
	}
	return i18n.T(question, strings.Join(names(ts), ", "))
}

// merge asks which of ts to keep, the most used first, and renames the
// others to it.
func (p *Page) merge(w *gg.Window, ts []client.Tag) {
	title := i18n.T("tags.merge")
	if len(ts) < 2 {
		kit.Message(w, title, i18n.T("tags.merge_need_two"))
		return
	}
	ts = slices.Clone(ts)
	slices.SortStableFunc(ts, func(a, b client.Tag) int { return b.Uses() - a.Uses() })
	labels := make([]string, len(ts))
	for i, t := range ts {
		labels[i] = fmt.Sprintf("%s (%d)", t.Name, t.Uses())
	}
	kit.Choose(w, title, i18n.T("tags.merge_into"), labels, func(w *gg.Window, i int) {
		keep := ts[i].Name
		var others []string
		for _, t := range ts {
			if t.Name != keep {
				others = append(others, t.Name)
			}
		}
		kit.Choose(w, title, i18n.T("tags.merge_confirm", strings.Join(others, ", "), keep), []string{title}, func(w *gg.Window, _ int) {
			kit.Go(w, func(ctx context.Context) error { return p.cl.MergeTags(ctx, others, keep) }, func(w *gg.Window, err error) {
				if err != nil {
					kit.Error(w, title, errors.New(i18n.T("tags.merge_failed", err.Error())))
				}
				p.list.Reload(w)
			})
		})
	})
}
