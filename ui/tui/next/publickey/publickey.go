// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package publickey is the public key list: create from an authorized_keys
// line, edit, the accounts a key is linked to (as chips in the form or on
// a checkbox page), duplicate and delete.
package publickey

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/next/links"
)

type record struct {
	key   client.PublicKey
	links []link
	// accounts the key gives access to; a global key reaches all
	activeAccounts, totalAccounts int
}

// link is a chip in the form: an account and when its link expires.
type link struct {
	account client.AccountId
	label   string
	expires time.Time
}

func (l link) active(now time.Time) bool { return l.expires.IsZero() || l.expires.After(now) }

// store loads and saves public keys. It keeps the accounts of the last load
// for the account chips.
type store struct {
	cl       client.Client
	mu       sync.Mutex
	accounts []client.Account
}

// New is the public key list.
func New(cl client.Client) *crud.List[record, client.PublicKeyId] {
	k := &store{cl: cl}
	accounts := key.NewBinding(key.WithKeys("l"), key.WithHelp("l", i18n.T("public_key.btn_accounts")))
	return crud.New(i18n.Text("public_key.entity_singular"), i18n.Text("public_key.entity_plural"),
		func(r record) client.PublicKeyId { return r.key.Id }, k.list).
		Columns(columns()...).
		Create(crud.CreateForm(k.createRows, k.create).Duplicate(duplicate)).
		Update(crud.UpdateForm(k.updateRows, toUpdate, k.update)).
		Delete(func(ctx context.Context, id client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, id) }).
		DeleteMany(func(ctx context.Context, ids []client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, ids...) }).
		Multi().
		Search().
		Filters(crud.FlagFilter(i18n.Text("public_key.col_global"), func(r record) bool { return r.key.IsGlobal })).
		Actions(crud.One(i18n.Text("public_key.btn_accounts"), accounts, k.openAccounts)).
		ReloadAfterChange()
}

func (k *store) knownAccounts() []client.Account {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.accounts
}

func (k *store) label(id client.AccountId) string {
	accounts := k.knownAccounts()
	if i := slices.IndexFunc(accounts, func(a client.Account) bool { return a.Id == id }); i >= 0 {
		return accounts[i].String()
	}
	return fmt.Sprintf("#%d", id)
}

func (k *store) list(ctx context.Context) ([]record, error) {
	accounts, err := k.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	k.accounts = accounts
	k.mu.Unlock()
	pks, err := k.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	records := make([]record, len(pks))
	for i, pk := range pks {
		if records[i], err = k.record(ctx, k.cl, pk); err != nil {
			return nil, err
		}
	}
	return records, nil
}

func (k *store) record(ctx context.Context, cl client.Client, pk client.PublicKey) (record, error) {
	ls, err := cl.ListLinksForPublicKey(ctx, pk.Id, true)
	if err != nil {
		return record{}, err
	}
	active, err := cl.ListAccountsLinkedToPublicKey(ctx, pk.Id, false)
	if err != nil {
		return record{}, err
	}
	all, err := cl.ListAccountsLinkedToPublicKey(ctx, pk.Id, true)
	if err != nil {
		return record{}, err
	}
	chips := make([]link, len(ls))
	for i, l := range ls {
		chips[i] = link{l.AccountId, k.label(l.AccountId), l.ExpiresAt}
	}
	return record{pk, chips, len(active), len(all)}, nil
}

func (k *store) create(ctx context.Context, d createData) (r record, err error) {
	comment := d.Comment
	if comment == "" {
		comment = d.Key.Comment
	}
	err = k.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		pk, err := cl.CreatePublicKey(ctx, d.Key.Algorithm+" "+d.Key.Data, comment, d.Description, d.IsGlobal, d.ExpiresAt)
		if err != nil {
			return err
		}
		if err := syncLinks(ctx, cl, pk.Id, nil, d.Accounts); err != nil {
			return err
		}
		r, err = k.record(ctx, cl, pk)
		return err
	})
	return r, err
}

func (k *store) update(ctx context.Context, id client.PublicKeyId, d updateData) (r record, err error) {
	err = k.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		pk, err := cl.UpdatePublicKey(ctx, id, d.Comment, d.Description, d.IsGlobal, d.ExpiresAt)
		if err != nil {
			return err
		}
		old, err := cl.ListLinksForPublicKey(ctx, id, true)
		if err != nil {
			return err
		}
		if err := syncLinks(ctx, cl, id, old, d.Accounts); err != nil {
			return err
		}
		r, err = k.record(ctx, cl, pk)
		return err
	})
	return r, err
}

// syncLinks turns the links old into want: it creates links, updates their
// expiry and deletes them.
func syncLinks(ctx context.Context, cl client.Client, key client.PublicKeyId, old []client.Link, want []link) error {
	had := make(map[client.AccountId]time.Time, len(old))
	for _, l := range old {
		had[l.AccountId] = l.ExpiresAt
	}
	for _, l := range want {
		expires, ok := had[l.account]
		delete(had, l.account)
		var err error
		switch {
		case !ok:
			_, err = cl.CreateLink(ctx, l.account, key, l.expires)
		case !expires.Equal(l.expires):
			_, err = cl.UpdateLink(ctx, l.account, key, l.expires)
		}
		if err != nil {
			return err
		}
	}
	for account := range had {
		if err := cl.DeleteLink(ctx, account, key); err != nil {
			return err
		}
	}
	return nil
}

// openAccounts edits the links of r on a checkbox page.
func (k *store) openAccounts(c *kit.Ctx, r record) tea.Cmd {
	pk := r.key
	load := func(ctx context.Context) ([]links.Option, error) {
		accounts, err := k.cl.ListAccounts(ctx)
		if err != nil {
			return nil, err
		}
		ls, err := k.cl.ListLinksForPublicKey(ctx, pk.Id, true)
		if err != nil {
			return nil, err
		}
		options := make([]links.Option, len(accounts))
		for i, a := range accounts {
			linked := slices.ContainsFunc(ls, func(l client.Link) bool { return l.AccountId == a.Id })
			options[i] = links.Option{int(a.Id), a.String(), linked}
		}
		return options, nil
	}
	apply := func(ctx context.Context, add, remove []int) error {
		return k.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
			for _, id := range add {
				if _, err := cl.CreateLink(ctx, client.AccountId(id), pk.Id, time.Time{}); err != nil {
					return err
				}
			}
			for _, id := range remove {
				if err := cl.DeleteLink(ctx, client.AccountId(id), pk.Id); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return links.Open(c, i18n.Text("link_select.accounts_title", pk.Comment), i18n.Text("link_select.accounts_intro"),
		i18n.Text("public_key.no_accounts"), load, apply, func() tea.Cmd { return crud.Reload(c) })
}

// formatTime shows a time in the local zone; the zero time is never.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return i18n.T("crud.never")
	}
	return t.Local().Format("2006-01-02 15:04")
}

func ratio(active, total int) string { return fmt.Sprintf("%d/%d", active, total) }

func activeLinks(r record) int {
	now := time.Now()
	n := 0
	for _, l := range r.links {
		if l.active(now) {
			n++
		}
	}
	return n
}

func columns() []widget.Column[record] {
	text := func(title string, width int, value func(r record) string) widget.Column[record] {
		return widget.Column[record]{i18n.Text(title), width, value, widget.CompareText(value)}
	}
	global := func(r record) string {
		if r.key.IsGlobal {
			return "✓"
		}
		return ""
	}
	return []widget.Column[record]{
		text("public_key.col_comment", 0, func(r record) string { return r.key.Comment }),
		text("public_key.col_description", 0, func(r record) string { return r.key.Description }),
		{i18n.Text("public_key.col_global"), 7, global, widget.CompareBool(func(r record) bool { return r.key.IsGlobal })},
		{i18n.Text("public_key.col_expires_at"), 17, func(r record) string { return formatTime(r.key.ExpiresAt) }, compareExpiry},
		text("public_key.col_algorithm", 12, func(r record) string { return r.key.Algorithm }),
		{i18n.Text("public_key.col_links"), 0, func(r record) string { return ratio(activeLinks(r), len(r.links)) }, widget.CompareBy(activeLinks)},
		{i18n.Text("public_key.col_accounts"), 0, func(r record) string { return ratio(r.activeAccounts, r.totalAccounts) },
			widget.CompareBy(func(r record) int { return r.activeAccounts })},
	}
}

// compareExpiry sorts keys that never expire last.
func compareExpiry(a, b record) int {
	ta, tb := a.key.ExpiresAt, b.key.ExpiresAt
	if ta.IsZero() || tb.IsZero() {
		return widget.CompareBool(time.Time.IsZero)(ta, tb)
	}
	return ta.Compare(tb)
}
