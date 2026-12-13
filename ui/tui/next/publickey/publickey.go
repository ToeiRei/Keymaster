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
	links []accountChip
	// accounts the key gives access to; a global key reaches all
	activeAccounts, totalAccounts int
}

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
		Create(crud.CreateForm(k.createRows, k.create).Duplicate(duplicate).Confirm(confirmKey)).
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
	allLinks, err := k.cl.ListLinks(ctx, true)
	if err != nil {
		return nil, err
	}
	linksByKey := make(map[client.PublicKeyId][]client.Link)
	for _, link := range allLinks {
		linksByKey[link.PublicKeyId] = append(linksByKey[link.PublicKeyId], link)
	}
	now := time.Now()
	records := make([]record, len(pks))
	for i, pk := range pks {
		records[i] = k.record(pk, linksByKey[pk.Id], len(accounts), now)
	}
	return records, nil
}

// record is pk with its links ls; accounts is the number of all accounts.
func (k *store) record(pk client.PublicKey, ls []client.Link, accounts int, now time.Time) record {
	chips := make([]accountChip, len(ls))
	for i, l := range ls {
		chips[i] = accountChip{l.AccountId, k.label(l.AccountId), l.ExpiresAt}
	}
	active, total := reach(pk, ls, accounts, now)
	return record{pk, chips, active, total}
}

// reach counts the accounts pk gives access to, as ListAccountsLinkedToPublicKey
// does without (active) and with (total) expired ones: a global key reaches
// all accounts unless it expired, any other key the accounts of its links;
// only the link's expiry counts there.
func reach(pk client.PublicKey, ls []client.Link, accounts int, now time.Time) (active, total int) {
	if pk.IsGlobal {
		if links.Expired(pk.ExpiresAt, now) {
			return 0, accounts
		}
		return accounts, accounts
	}
	for _, l := range ls {
		if !links.Expired(l.ExpiresAt, now) {
			active++
		}
	}
	return active, len(ls)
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
		r = k.saved(pk, d.Accounts)
		return nil
	})
	return r, err
}

// saved is the record of pk after saving it with the links want, built
// without reading back: the list reloads after a change (ReloadAfterChange)
// and takes only the id, the rest is what it would show without reloading.
func (k *store) saved(pk client.PublicKey, want []accountChip) record {
	ls := make([]client.Link, len(want))
	for i, ch := range want {
		ls[i] = client.Link{ch.ID, pk.Id, ch.Expires}
	}
	return k.record(pk, ls, len(k.knownAccounts()), time.Now())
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
		r = k.saved(pk, d.Accounts)
		return nil
	})
	return r, err
}

// syncLinks turns the links old of key into want.
func syncLinks(ctx context.Context, cl client.Client, key client.PublicKeyId, old []client.Link, want []accountChip) error {
	had := make([]accountChip, len(old))
	for i, l := range old {
		had[i] = accountChip{l.AccountId, "", l.ExpiresAt}
	}
	var changes []client.LinkChange
	collect := func(kind client.LinkChangeKind) func(client.AccountId, time.Time) error {
		return func(a client.AccountId, expires time.Time) error {
			changes = append(changes, client.LinkChange{kind, a, key, expires})
			return nil
		}
	}
	err := links.Sync(had, want, links.Changes[client.AccountId]{
		Create: collect(client.LinkCreate),
		Update: collect(client.LinkUpdate),
		Delete: func(a client.AccountId) error { return collect(client.LinkDelete)(a, time.Time{}) },
	})
	if err != nil || len(changes) == 0 {
		return err
	}
	return cl.ChangeLinks(ctx, changes...)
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
		var changes []client.LinkChange
		for _, id := range add {
			changes = append(changes, client.LinkChange{client.LinkCreate, client.AccountId(id), pk.Id, time.Time{}})
		}
		for _, id := range remove {
			changes = append(changes, client.LinkChange{client.LinkDelete, client.AccountId(id), pk.Id, time.Time{}})
		}
		if len(changes) == 0 {
			return nil
		}
		return k.cl.ChangeLinks(ctx, changes...)
	}
	return links.Open(c, i18n.Text("link_select.accounts_title", pk.Comment), i18n.Text("link_select.accounts_intro"),
		i18n.Text("public_key.no_accounts"), load, apply, func() tea.Cmd { return crud.Reload(c) })
}

func ratio(active, total int) string { return fmt.Sprintf("%d/%d", active, total) }

func activeLinks(r record) int {
	now := time.Now()
	n := 0
	for _, l := range r.links {
		if l.Active(now) {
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
		{i18n.Text("public_key.col_expires_at"), 17, func(r record) string { return links.FormatTime(r.key.ExpiresAt) }, compareExpiry},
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
