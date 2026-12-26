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
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the tag page's own controls.
const (
	ID      = "tags"
	MergeID = "tags_merge"
	NameID  = "tag_name"
	ColorID = "tag_color"
	// what uses the selected tag, from the menu and from its details
	KeysID     = "tags_keys"
	AccountsID = "tags_accounts"
	UsedID     = "tags_rules"
	EditID     = "tags_detail_edit"
)

const (
	// detailRoom is the width from which the details stand beside the list
	// without squeezing it.
	detailRoom = 1100
	// narrowRoom is the width below which the description has no place.
	narrowRoom = 700
)

// Page is the tag list: rename a tag, set its color and description, find
// look-alike tags and merge them, add and delete tags. Typing a new one at a
// key or an account makes it too.
type Page struct {
	cl   client.Client
	list *crud.List[client.Tag]
	// cols are the columns of the list, which shares them, see fit
	cols []table.Column[client.Tag]

	// the look-alikes of the last load, written off the frame thread
	mu      sync.Mutex
	similar map[string][]string
}

var (
	_ kit.Refresher = (*Page)(nil)
	_ kit.Headed    = (*Page)(nil)
	_ kit.Subtitled = (*Page)(nil)
	_ kit.Placed    = (*Page)(nil)
)

// New is the tag page.
func New(cl client.Client) *Page {
	p := &Page{cl: cl}
	p.cols = p.columns()
	p.list = crud.New(ID, i18n.T("tags.entity_singular"), i18n.T("tags.entity_plural"),
		func(t client.Tag) string { return t.Name }, p.load, p.cols...).
		Headed().
		Detail(p.detail).DetailFrom(detailRoom).
		Groupings(byPrefix()).
		Create(p.creator).CreateLabel(i18n.T("tags.add")).
		Edit(p.editor).
		Delete(p.remove).Ask(removeQuestion).
		Hold(func(ctx context.Context, t client.Tag) (client.Tag, func(), error) {
			return client.HoldTag(ctx, cl, t.Name)
		}).
		FilterBy("similar", stage.IconTag, i18n.T("tags.col_similar"), p.similarOptions,
			func(t client.Tag, _ []string) bool { return len(p.like(t.Name)) > 0 }).
		Blank(crud.Blank{Picture: tagPicture, Title: i18n.T("tags.blank_title"), Text: i18n.T("tags.blank_text")}).
		Action(crud.Action[client.Tag]{ID: KeysID, Label: i18n.T("tags.show_keys"), Icon: stage.IconKey,
			Do: func(w *gg.Window, ts []client.Tag) { showUse(w, "publickeys", ts[0].Name) }}).
		Action(crud.Action[client.Tag]{ID: AccountsID, Label: i18n.T("tags.show_accounts"), Icon: stage.IconAccount,
			Do: func(w *gg.Window, ts []client.Tag) { showUse(w, "accounts", ts[0].Name) }}).
		Action(crud.Action[client.Tag]{ID: UsedID, Label: i18n.T("tags.show_rules"), Icon: stage.IconRule,
			Do: func(w *gg.Window, ts []client.Tag) { showUse(w, RulesID, ts[0].Name) }}).
		Action(crud.Action[client.Tag]{ID: MergeID, Label: i18n.T("tags.merge"), Icon: stage.IconMove, Many: true, Do: p.merge})
	return p
}

// showUse goes to page and shows there what carries the tag.
func showUse(w *gg.Window, page, tag string) {
	kit.GoTo(w, kit.Place{Page: page, Filters: map[string][]string{"tag": {tag}}})
}

// View is the page; in a wide window the details stand beside the list.
func (p *Page) View(w *gg.Window) gg.View {
	p.fit(kit.Room(w))
	return p.list.View(w)
}

// fit drops the description where the columns do not fit beside it: the table
// only drops a column that does not take the rest, so the name takes that then.
// Without this the headers of the counts would be cut off.
func (p *Page) fit(room float32) {
	narrow := room < narrowRoom
	for i, c := range p.cols {
		switch c.ID {
		case "name":
			p.cols[i].Fill = narrow
		case "description":
			p.cols[i].Fill = !narrow
		}
	}
}

// Subtitle says what tags are for.
func (p *Page) Subtitle() string { return i18n.T("tags.subtitle") }

// Actions are the buttons of the header; the blank page has none.
func (p *Page) Actions(w *gg.Window) []gg.View {
	if p.list.Loaded() && len(p.list.All()) == 0 {
		return nil
	}
	return p.list.Actions(w)
}

// Place shows the tag the place names.
func (p *Page) Place(w *gg.Window, pl kit.Place) { p.list.Place(w, pl) }

// Refresh loads the list again.
func (p *Page) Refresh(w *gg.Window) { p.list.Reload(w) }

// Command does what a shortcut asks of the list.
func (p *Page) Command(w *gg.Window, c kit.Command) bool { return p.list.Command(w, c) }

// similarOptions offers to show the look-alikes only, if there are any.
func (p *Page) similarOptions() []stage.Option {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.similar) == 0 {
		return nil
	}
	return []stage.Option{{Value: "similar", Label: i18n.T("tags.filter_similar")}}
}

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

func count(id, title string, rank int, n func(client.Tag) int) table.Column[client.Tag] {
	return table.Column[client.Tag]{ID: id, Title: i18n.T(title), Width: 72, Rank: rank, Text: func(t client.Tag) string { return strconv.Itoa(n(t)) },
		Compare: func(a, b client.Tag) int { return cmp.Compare(n(a), n(b)) },
		Look: func(t client.Tag) table.Look {
			if n(t) == 0 {
				return table.Look{Tone: kit.ToneMuted}
			}
			return table.Look{}
		}}
}

func look(t client.Tag) table.Look {
	return table.Look{Color: client.TagColor(t.Name, t.Color), Bold: true}
}

func (p *Page) columns() []table.Column[client.Tag] {
	color := func(t client.Tag) table.Look { return table.Look{Color: client.TagColor(t.Name, t.Color)} }
	return []table.Column[client.Tag]{
		{ID: "name", Title: i18n.T("tags.col_name"), Width: 140, Text: func(t client.Tag) string { return t.Name }, Look: look},
		{ID: "color", Title: i18n.T("tags.col_color"), Width: 96, Hidden: true, Text: func(t client.Tag) string { return client.TagColorText(t.Name, t.Color) }, Look: color},
		{ID: "description", Title: i18n.T("tags.col_description"), Width: 160, Fill: true, Rank: 4,
			Text: func(t client.Tag) string { return cmp.Or(t.Description, "–") },
			Look: func(client.Tag) table.Look { return table.Look{Tone: kit.ToneMuted} }},
		count("keys", "tags.col_keys", 1, func(t client.Tag) int { return t.PublicKeys }),
		count("accounts", "tags.col_accounts", 2, func(t client.Tag) int { return t.Accounts }),
		count("rules", "tags.col_rules", 3, func(t client.Tag) int { return t.Rules }),
		{ID: "similar", Title: i18n.T("tags.col_similar"), Width: 140, Hidden: true, Text: func(t client.Tag) string { return strings.Join(p.like(t.Name), ", ") }},
	}
}

// detail is the tag beside the list: what uses it, as ways to it, and its
// look-alikes.
func (p *Page) detail(s *stage.Stage, t client.Tag, width float32) gg.View {
	inner := width - 32
	hue, _ := kit.Hue(client.TagColor(t.Name, t.Color))
	views := []gg.View{p.list.DetailHead(s, width, inner, func(inner float32) gg.View {
		name := s.Short(t.Name, stage.SizeTitle, true, inner-20)
		if name != t.Name {
			return s.Paragraph(t.Name, s.Colors.Text, stage.SizeText, true, inner)
		}
		return stage.Row(inner, 10, stage.Dot(hue), s.Text(name, s.Colors.Text, stage.SizeTitle, true))
	})}
	if t.Description != "" {
		views = append(views, s.Paragraph(t.Description, s.Muted, stage.SizeText, false, inner))
	}
	uses := []struct {
		id, icon, title, page string
		n                     int
	}{
		{KeysID, stage.IconKey, "tags.col_keys", "publickeys", t.PublicKeys},
		{AccountsID, stage.IconAccount, "tags.col_accounts", "accounts", t.Accounts},
		{UsedID, stage.IconRule, "tags.col_rules", RulesID, t.Rules},
	}
	parts := []gg.View{nil}
	for _, u := range uses {
		parts = append(parts, s.ListRow(u.id+"_detail", i18n.T(u.title), width, 48, func(w *gg.Window) { showUse(w, u.page, t.Name) },
			s.Icon(u.icon, 16, s.Muted), s.Text(i18n.T(u.title), s.Colors.Text, stage.SizeText, false), stage.Gap(),
			s.Text(strconv.Itoa(u.n), s.Colors.Text, stage.SizeText, true), s.Icon(stage.IconRight, 16, s.Muted)))
	}
	parts[0] = stage.Inset(width, stage.Rest, views...)
	var below []gg.View
	if like := p.like(t.Name); len(like) > 0 {
		below = append(below, s.Paragraph(i18n.T("tags.col_similar")+": "+strings.Join(like, ", "), s.Warn, stage.SizeSmall, false, inner))
	}
	if t.Uses() == 0 {
		below = append(below, s.Paragraph(i18n.T("tags.unused"), s.Muted, stage.SizeSmall, false, inner))
	}
	below = append(below, s.Button(stage.Button{ID: EditID, Label: i18n.T("crud.btn_edit"), Icon: stage.IconEdit, Do: func(w *gg.Window) { p.list.StartEdit(w, t) }}))
	c := s.Sheet(width, "", nil, append(parts, stage.Inset(width, stage.Rest, below...))...)
	c.Sizing = gg.FixedFill
	return gg.Column(c)
}

// remove deletes tags with all that needs them.
func (p *Page) remove(ctx context.Context, ts []client.Tag) error {
	for _, t := range ts {
		if err := client.DeleteTag(ctx, p.cl, t.Name); err != nil {
			return err
		}
	}
	return nil
}

// removeQuestion tells what goes with the tags.
func removeQuestion(ts []client.Tag) string {
	question := i18n.T("tags.delete_one", ts[0].Name)
	if len(ts) > 1 {
		question = i18n.T("tags.delete_many", len(ts))
	}
	used, rules := 0, 0
	for _, t := range ts {
		used += t.PublicKeys + t.Accounts
		rules = max(rules, t.Rules)
	}
	switch {
	case rules > 0:
		return question + "\n\n" + i18n.T("tags.delete_rules")
	case used > 0:
		return question + "\n\n" + i18n.T("tags.delete_used")
	}
	return question
}

func (p *Page) creator() *crud.Editor {
	d := client.Tag{}
	return &crud.Editor{
		Title:     i18n.T("tags.add"),
		SaveLabel: i18n.T("tags.add"),
		Form:      form.New(append([]form.Field{form.NewParsed(NameID, i18n.T("tags.form.name_label"), &d.Name, client.NormalizeTag, same).Placeholder(i18n.T("tags.form.name_placeholder")).Required()}, looks(&d)...)...),
		Save:      func(ctx context.Context) error { return client.CreateTag(ctx, p.cl, d) },
	}
}

func same(s string) string { return s }

// looks are the fields for the color and the description of d.
func looks(d *client.Tag) []form.Field {
	return []form.Field{
		form.NewColor(ColorID, i18n.T("tags.form.color_label"), &d.Color, client.TagColorAuto,
			func() string { return client.TagColor(d.Name, "") }).Normalize(client.ParseTagColor),
		form.NewText("tag_description", i18n.T("tags.form.description_label"), &d.Description).
			Placeholder(i18n.T("tags.form.description_placeholder")),
	}
}

func (p *Page) editor(t client.Tag) *crud.Editor {
	d := t
	return &crud.Editor{
		Title: i18n.T("crud.btn_edit") + " · " + t.Name,
		Form: form.New(append([]form.Field{
			form.NewParsed(NameID, i18n.T("tags.form.name_label"), &d.Name, client.NormalizeTag, same).Required(),
			form.Note(func() string { return i18n.T("tags.form.name_hint") }),
		}, looks(&d)...)...),
		Save: func(ctx context.Context) error {
			d := d
			if t.Uses() == 0 {
				// it would be gone
				d = client.PinTag(d)
			}
			return p.cl.EditTag(ctx, t.Name, d)
		},
	}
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
