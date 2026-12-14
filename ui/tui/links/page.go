// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package links edits one side of the account <-> public key links: a form
// field summing them up opens a page listing everything that could be
// linked, where each link is switched on or off and given an expiry.
package links

import (
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// Texts name the records on the other side of the links.
type Texts struct {
	Singular, Plural fmt.Stringer
}

// NewField is a form field holding links as chips. It shows how many there
// are; enter opens the page over candidates, whose result goes back into the
// form only when applied. Saving stays with the form.
func NewField[ID comparable](id string, label fmt.Stringer, texts Texts, candidates func() []Chip[ID]) *form.Picker[[]Chip[ID]] {
	open := func(c *kit.Ctx, current []Chip[ID], set func([]Chip[ID]) tea.Cmd) tea.Cmd {
		router, ok := kit.Nearest[*layout.Router](c)
		if !ok {
			return nil
		}
		router.Push(newPage(label, texts, current, candidates(), set))
		return nil
	}
	return form.NewPicker(id, label, open, summary[ID])
}

// summary is the field text: how many links there are and how many expired.
func summary[ID comparable](chips []Chip[ID]) string {
	now := time.Now()
	expired := 0
	for _, ch := range chips {
		if !ch.Active(now) {
			expired++
		}
	}
	switch {
	case len(chips) == 0:
		return i18n.T("links.none")
	case expired > 0:
		return i18n.T("links.count_expired", len(chips), expired)
	}
	return i18n.T("links.count", len(chips))
}

// Row is a record that could be linked, whether it is and until when.
// Unlinking keeps the expiry, so linking again restores it.
type Row[ID comparable] struct {
	ID      ID
	Label   string
	Linked  bool
	Expires time.Time
}

// rows are the candidates marked by current, linked ones first; links to
// records that are no candidates (any more) stay listed.
func rows[ID comparable](current, candidates []Chip[ID]) []Row[ID] {
	var linked, free []Row[ID]
	for _, ch := range current {
		linked = append(linked, Row[ID]{ch.ID, ch.Label, true, ch.Expires})
	}
	for _, ch := range candidates {
		if !slices.ContainsFunc(current, func(cur Chip[ID]) bool { return cur.ID == ch.ID }) {
			free = append(free, Row[ID]{ch.ID, ch.Label, false, time.Time{}})
		}
	}
	return append(linked, free...)
}

// chips are the links of rs, in the order of current first.
func chips[ID comparable](current []Chip[ID], rs []Row[ID]) []Chip[ID] {
	out := []Chip[ID]{}
	for _, r := range rs {
		if r.Linked {
			out = append(out, Chip[ID]{r.ID, r.Label, r.Expires})
		}
	}
	pos := func(id ID) int {
		if i := slices.IndexFunc(current, func(ch Chip[ID]) bool { return ch.ID == id }); i >= 0 {
			return i
		}
		return len(current)
	}
	slices.SortStableFunc(out, func(a, b Chip[ID]) int { return pos(a.ID) - pos(b.ID) })
	return out
}

// same reports whether two lists hold the same links; times compare as
// instants, whatever their zone.
func same[ID comparable](a, b []Chip[ID]) bool {
	return slices.EqualFunc(a, b, func(x, y Chip[ID]) bool { return x.ID == y.ID && x.Expires.Equal(y.Expires) })
}

// Page lists the candidates of one field: the checkbox is the link, enter
// sets its expiry. Changes stay on the page until applied; leaving with
// changes asks first.
type Page[ID comparable] struct {
	title   fmt.Stringer
	current []Chip[ID]
	set     func([]Chip[ID]) tea.Cmd
	list    *crud.List[Row[ID], ID]
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page[int])(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page[int])(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page[int])(nil)

func newPage[ID comparable](title fmt.Stringer, texts Texts, current, candidates []Chip[ID], set func([]Chip[ID]) tea.Cmd) *Page[ID] {
	p := &Page[ID]{title: title, current: current, set: set}
	p.list = crud.NewLocal(texts.Singular, texts.Plural, func(r Row[ID]) ID { return r.ID }, rows(current, candidates)).
		Columns(columns[ID]()...).
		Toggles(
			func(r Row[ID]) bool { return r.Linked },
			func(r Row[ID], on bool) Row[ID] { r.Linked = on; return r },
		).
		Actions(
			crud.One(i18n.Text("links.btn_expiry"), keys.Open(), p.edit),
			crud.Always[Row[ID]](i18n.Text("crud.btn_cancel"), keys.Cancel(), p.cancel),
			crud.Always[Row[ID]](i18n.Text("links.btn_apply"), keys.Save(), p.apply),
		).
		Search()
	return p
}

func columns[ID comparable]() []widget.Column[Row[ID]] {
	expires := func(r Row[ID]) string {
		switch {
		case !r.Linked:
			return ""
		case Expired(r.Expires, time.Now()):
			return i18n.T("links.expired_at", FormatTime(r.Expires))
		}
		return FormatTime(r.Expires)
	}
	label := func(r Row[ID]) string { return r.Label }
	return []widget.Column[Row[ID]]{
		{i18n.Text("links.col_name"), 0, label, widget.CompareText(label)},
		{i18n.Text("links.col_expires"), 26, expires, widget.CompareText(expires)},
	}
}

func (p *Page[ID]) Title() string               { return p.title.String() }
func (p *Page[ID]) Children() []kit.Component   { return []kit.Component{p.list} }
func (p *Page[ID]) FocusedChild() kit.Component { return p.list }
func (p *Page[ID]) Render(c *kit.Ctx, w, h int) string {
	return c.RenderAt(p.list, 0, 0, w, h)
}

func (p *Page[ID]) result() []Chip[ID] { return chips(p.current, p.list.Records()) }

// changed reports links changed on the page.
func (p *Page[ID]) changed() bool { return !same(p.result(), p.current) }

// cancel leaves the page and drops its changes.
func (p *Page[ID]) cancel(c *kit.Ctx) tea.Cmd {
	p.leave(c)
	return nil
}

func (p *Page[ID]) leave(c *kit.Ctx) {
	if router, ok := kit.Nearest[*layout.Router](c); ok && router.Top() == kit.Component(p) {
		router.Pop()
	}
}

// apply hands the links to the form; unchanged ones leave it untouched.
func (p *Page[ID]) apply(c *kit.Ctx) tea.Cmd {
	if !p.changed() {
		p.leave(c)
		return nil
	}
	result := p.result()
	p.current = result
	p.leave(c)
	return p.set(result)
}

type expiry struct {
	ExpiresAt time.Time `form:"expires_at"`
}

// edit sets the expiry of r in a popup; it links r.
func (p *Page[ID]) edit(c *kit.Ctx, r Row[ID]) tea.Cmd {
	f := form.New[expiry](
		form.NewDateTime("expires_at", i18n.Text("link.form.expires_at_label")).
			Hint(i18n.Text("links.edit_expires_hint")),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
		).Right(),
	).SetInitial(expiry{r.Expires})
	f.WindowTitle(i18n.RawText(r.Label)).
		Compact().
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, d expiry, err error) tea.Cmd {
			if err != nil {
				return nil
			}
			c.Close()
			// the field holds minutes: an untouched expiry keeps its seconds
			if !d.ExpiresAt.Equal(r.Expires.Truncate(time.Minute)) {
				r.Expires = d.ExpiresAt
			}
			r.Linked = true
			p.list.Replace(r)
			return nil
		})
	c.Open(f)
	return nil
}
