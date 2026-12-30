// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package links is the page that gives one key to accounts, or one account
// its keys: a checkbox for each, saved together.
package links

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

// Key opens the page from the key and the account list.
func Key() key.Binding {
	return key.NewBinding(key.WithKeys("l"), key.WithHelp("l", i18n.T("links.key")))
}

// row is a record that can be linked.
type row struct {
	key         client.PublicKeyId
	account     client.AccountId
	name        string
	description string
	tags        []string
	// note says why a link has no effect now, e.g. an inactive account
	note string
	link ruleset.Link
	on   bool
}

// id is unique on a page: one side is the same in all rows.
func (r row) id() string { return fmt.Sprint(r.key, "-", r.account) }

// fixed rows are reached by a wider rule, which this page leaves alone.
func (r row) fixed() bool { return len(r.link.Others) > 0 }

func (r row) checked() bool { return r.on || r.fixed() }

func (r row) tagNames() []string { return r.tags }

type loaded struct {
	rows []row
	tags []client.Tag
	err  error
}

// KeyName is the comment of k, or its type without one.
func KeyName(k client.PublicKey) string { return cmp.Or(k.Comment, k.Algorithm) }

// Accounts opens the accounts of key; done runs after a change was saved.
func Accounts(c *kit.Ctx, cl client.Client, key client.PublicKey, done func() tea.Cmd) tea.Cmd {
	return open(c, cl, i18n.Text("links.accounts_title", KeyName(key)), i18n.Text("account.entity_plural"), i18n.Text("account.inactive"), done, func(ctx context.Context, rules []client.Rule, now time.Time) ([]row, error) {
		k, err := cl.GetPublicKey(ctx, key.Id)
		if err != nil {
			return nil, err
		}
		accounts, err := cl.ListAccounts(ctx)
		if err != nil {
			return nil, err
		}
		rows := make([]row, len(accounts))
		for i, a := range accounts {
			l := ruleset.LinkOf(rules, k, a, now)
			rows[i] = row{k.Id, a.Id, a.Address(), a.Description, a.Tags, "", l, l.Linked(now)}
			if !a.IsActive {
				rows[i].note = i18n.T("links.account_inactive")
			}
		}
		return rows, nil
	})
}

// Keys opens the keys of account; done runs after a change was saved.
func Keys(c *kit.Ctx, cl client.Client, account client.Account, done func() tea.Cmd) tea.Cmd {
	return open(c, cl, i18n.Text("links.keys_title", account.Address()), i18n.Text("public_key.entity_plural"), i18n.Text("rules.expired"), done, func(ctx context.Context, rules []client.Rule, now time.Time) ([]row, error) {
		a, err := cl.GetAccount(ctx, account.Id)
		if err != nil {
			return nil, err
		}
		pks, err := cl.ListPublicKeys(ctx)
		if err != nil {
			return nil, err
		}
		rows := make([]row, len(pks))
		for i, k := range pks {
			l := ruleset.LinkOf(rules, k, a, now)
			rows[i] = row{k.Id, a.Id, KeyName(k), k.Description, k.Tags, "", l, l.Linked(now)}
			if client.Expired(k.ExpiresAt, now) {
				rows[i].note = i18n.T("links.key_expired")
			}
		}
		return rows, nil
	})
}

// open loads the rows and then shows the page; noted names the filter for
// rows with a note.
func open(c *kit.Ctx, cl client.Client, title, plural, noted fmt.Stringer, done func() tea.Cmd, load func(context.Context, []client.Rule, time.Time) ([]row, error)) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	now := time.Now()
	work := func(ctx context.Context, _ progress.Report) loaded {
		rules, err := cl.ListRules(ctx, true)
		if err != nil {
			return loaded{nil, nil, err}
		}
		tagList, err := cl.ListTags(ctx)
		if err != nil {
			return loaded{nil, nil, err}
		}
		rows, err := load(ctx, rules, now)
		return loaded{rows, tagList, err}
	}
	progress.New(progress.Spinner, i18n.Text("crud.loading", plural), work).Open(c, func(l loaded) tea.Cmd {
		if l.err != nil {
			message.Open(c, message.Error, i18n.Text("crud.error_loading", plural, l.err.Error()), nil)
			return nil
		}
		router.Push(newPage(cl, title, plural, noted, l, now, done))
		return nil
	})
	return nil
}

// Page is the checkbox list. Changes stay on the page until saved; leaving
// with changes asks first.
type Page struct {
	self  *kit.Ctx
	cl    client.Client
	title fmt.Stringer
	meta  tags.Meta
	now   time.Time
	list  *crud.List[row, string]
	done  func() tea.Cmd
	// refused is set once the user tried to change a fixed row
	refused bool
}

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Container]
var _ kit.Container = (*Page)(nil)

// [Page] implements [kit.Mounter]
var _ kit.Mounter = (*Page)(nil)

// [Page] implements [kit.Keyed]
var _ kit.Keyed = (*Page)(nil)

// [Page] implements [kit.Guarded]
var _ kit.Guarded = (*Page)(nil)

func newPage(cl client.Client, title, plural, noted fmt.Stringer, l loaded, now time.Time, done func() tea.Cmd) *Page {
	p := &Page{cl: cl, title: title, now: now, done: done}
	p.meta.Set(l.tags)
	// what is linked comes first, and stays in place while toggled
	slices.SortStableFunc(l.rows, func(a, b row) int { return widget.CompareBool(func(r row) bool { return !r.checked() })(a, b) })
	p.list = crud.NewLocal(title, title, row.id, l.rows).
		Columns(
			// the name says what is linked: never cut it
			widget.TextColumn(plural, layout.Fit(), func(r row) string { return r.name }),
			widget.TextColumn(i18n.Text("tags.col_description"), layout.Fit().Shrink(), func(r row) string { return r.description }),
			tags.Column(&p.meta, row.tagNames),
			widget.TextColumn(i18n.Text("links.col_state"), widget.AutoWidth(), p.state),
		).
		Toggles(row.checked, p.toggle).
		Search().
		Filters(
			tags.Filter(tagsOf(l.rows), row.tagNames),
			crud.OptionFilter(i18n.Text("links.col_state"),
				crud.FilterOption[row]{i18n.Text("links.filter_yes"), p.had},
				crud.FilterOption[row]{i18n.Text("links.filter_no"), func(r row) bool { return !p.had(r) }},
			),
			crud.FlagFilter(noted, func(r row) bool { return r.note != "" }),
		).
		Groupings(tags.Groupings(&p.meta, row.tagNames)...).
		Actions(
			// esc is the page's, so that it leaves the search first
			crud.Always[row](i18n.Text("crud.btn_cancel"), key.Binding{}, func(*kit.Ctx) tea.Cmd { return p.cancel() }),
			crud.Always[row](i18n.Text("crud.btn_save"), keys.Save(), func(*kit.Ctx) tea.Cmd { return p.save() }),
		)
	return p
}

// tagsOf returns the tags in use on rows, sorted.
func tagsOf(rows []row) []string {
	var names []string
	for _, r := range rows {
		names = append(names, r.tags...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// had reports whether r has access as saved, so that a filtered row stays
// in place while toggled.
func (p *Page) had(r row) bool { return r.fixed() || r.link.Linked(p.now) }

func (p *Page) toggle(r row, on bool) row {
	if r.fixed() {
		p.refused = true
	} else {
		r.on = on
	}
	return r
}

// state explains a row: the wider rules behind it, an expiry or why it has
// no effect.
func (p *Page) state(r row) string {
	var parts []string
	for _, o := range r.link.Others {
		parts = append(parts, i18n.T("links.via", via(o), o.Id))
	}
	expires := r.link.Direct.ExpiresAt
	switch {
	case r.fixed() || expires.IsZero():
	case !r.link.Linked(p.now) && !r.on:
		parts = append(parts, i18n.T("links.expired", widget.FormatTime(expires)))
	case r.link.Linked(p.now) && r.on:
		parts = append(parts, i18n.T("links.until", widget.FormatTime(expires)))
	}
	if r.note != "" {
		parts = append(parts, r.note)
	}
	return strings.Join(parts, ", ")
}

// via names what makes a rule wider than one key and one account.
func via(r client.Rule) string {
	var parts []string
	switch {
	case r.PublicKeyTag != "":
		parts = append(parts, r.PublicKeyTag)
	case r.AllKeys():
		parts = append(parts, i18n.T("rules.all_keys"))
	}
	switch {
	case r.AccountTag != "":
		parts = append(parts, r.AccountTag)
	case r.AllAccounts():
		parts = append(parts, i18n.T("rules.all_accounts"))
	}
	return strings.Join(parts, " → ")
}

func (p *Page) Mount(c *kit.Ctx) tea.Cmd { p.self = c; return nil }

func (p *Page) Children() []kit.Component   { return []kit.Component{p.list} }
func (p *Page) FocusedChild() kit.Component { return p.list }

func (p *Page) Bindings(*kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: keys.Exit(), Do: func(*kit.Ctx) tea.Cmd { return p.cancel() }}}
}

func (p *Page) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	head := st.Title.MaxWidth(w).Render(p.title.String())
	if slices.ContainsFunc(p.list.Records(), row.fixed) {
		hint := st.Muted
		if p.refused {
			hint = st.Warning
		}
		head = lipgloss.JoinVertical(lipgloss.Left, head, hint.Width(w).Render(i18n.T("links.fixed_hint")))
	}
	top := lipgloss.Height(head)
	return head + "\n" + c.RenderAt(p.list, 0, top, w, h-top)
}

func (p *Page) changes() ruleset.Relink {
	var ch ruleset.Relink
	for _, r := range p.list.Records() {
		if !r.fixed() {
			ch.Set(r.key, r.account, r.link, r.on, p.now)
		}
	}
	return ch
}

// Unsaved implements [kit.Guarded].
func (p *Page) Unsaved() bool { return !p.changes().Empty() }

func (p *Page) leave() {
	if router, ok := kit.Nearest[*layout.Router](p.self); ok && router.Top() == kit.Component(p) {
		router.Pop()
	}
}

func (p *Page) cancel() tea.Cmd {
	leave := func() tea.Cmd { p.leave(); return nil }
	if !p.Unsaved() {
		return leave()
	}
	return crud.DiscardGuard(p.self, leave)
}

func (p *Page) save() tea.Cmd {
	c, ch := p.self, p.changes()
	if ch.Empty() {
		p.leave()
		return nil
	}
	work := func(ctx context.Context, _ progress.Report) error { return ch.Save(ctx, p.cl) }
	progress.New(progress.Spinner, i18n.Text("links.saving"), work).Open(c, func(err error) tea.Cmd {
		if err != nil {
			message.Open(c, message.Error, i18n.Text("links.save_failed", err.Error()), nil)
			return nil
		}
		p.leave()
		return p.done()
	})
	return nil
}
