// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package account is the account list: onboarding a host, editing an
// account with its connector secret and public keys, linking keys,
// transferring and decommissioning.
package account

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
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/next/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/next/links"
)

type keyChip = links.Chip[client.PublicKeyId]

type record struct {
	account client.Account
	dirty   bool
	links   []keyChip
	// keys that can log in; global keys count too
	activeKeys, totalKeys int
}

// store loads and saves accounts. It keeps the public keys and connectors
// of the last load for the form.
type store struct {
	cl   client.Client
	copy func(string) error

	mu         sync.Mutex
	keys       []client.PublicKey
	connectors []string
}

// New is the account list; copy puts a transfer key on the clipboard.
func New(cl client.Client, copy func(string) error) *crud.List[record, client.AccountId] {
	s := &store{cl: cl, copy: copy}
	bind := func(k, help string) key.Binding {
		return key.NewBinding(key.WithKeys(k), key.WithHelp(k, i18n.T(help)))
	}
	return crud.New(i18n.Text("account.entity_singular"), i18n.Text("account.entity_plural"),
		func(r record) client.AccountId { return r.account.Id }, s.list).
		Columns(columns()...).
		Update(crud.UpdateForm(s.rows, toUpdate, s.update)).
		Search().
		Filters(
			crud.FlagFilter(i18n.Text("account.col_dirty"), func(r record) bool { return r.dirty }),
			crud.FlagFilter(i18n.Text("account.inactive"), func(r record) bool { return !r.account.IsActive }),
		).
		Actions(
			crud.Always[record](i18n.Text("account.btn_add"), keys.Create(), s.onboard),
			crud.One(i18n.Text("crud.delete"), keys.Delete(), s.confirmDecommission),
			crud.One(i18n.Text("account.btn_keys"), bind("p", "account.btn_keys"), s.openKeys),
			crud.One(i18n.Text("account.btn_transfer"), bind("t", "account.btn_transfer"), s.confirmTransfer),
		).
		ReloadAfterChange()
}

// changed reloads the list c belongs to and the dashboard.
func changed(c *kit.Ctx) tea.Cmd { return tea.Batch(crud.Reload(c), c.Emit(dashboard.Reload{})) }

func (s *store) cached() ([]client.PublicKey, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys, s.connectors
}

func (s *store) list(ctx context.Context) ([]record, error) {
	pks, err := s.cl.ListPublicKeys(ctx)
	if err != nil {
		return nil, err
	}
	connectors, err := s.cl.ListConnectorKeys(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.keys, s.connectors = pks, connectors
	s.mu.Unlock()

	accounts, err := s.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	dirty, err := s.cl.ListAccountsDirty(ctx)
	if err != nil {
		return nil, err
	}
	allLinks, err := s.cl.ListLinks(ctx, true)
	if err != nil {
		return nil, err
	}
	linksByAccount := make(map[client.AccountId][]client.Link)
	for _, link := range allLinks {
		linksByAccount[link.AccountId] = append(linksByAccount[link.AccountId], link)
	}
	ks := newKeySet(pks, time.Now())
	records := make([]record, len(accounts))
	for i, a := range accounts {
		records[i] = s.record(a, linksByAccount[a.Id], ks)
		records[i].dirty = slices.ContainsFunc(dirty, func(d client.Account) bool { return d.Id == a.Id })
	}
	return records, nil
}

// keySet counts the keys that reach an account, as ListPublicKeysLinkedToAccount
// does without (active) and with (total) expired ones: every global key
// unless it expired, plus the keys of the account's links unless the link
// expired; a linked key's own expiry does not count. A key counts once.
type keySet struct {
	now          time.Time
	byID         map[client.PublicKeyId]client.PublicKey
	global, live int // global keys, of these not expired
}

func newKeySet(pks []client.PublicKey, now time.Time) keySet {
	ks := keySet{now: now, byID: make(map[client.PublicKeyId]client.PublicKey, len(pks))}
	for _, k := range pks {
		ks.byID[k.Id] = k
		if k.IsGlobal {
			ks.global++
			if !links.Expired(k.ExpiresAt, now) {
				ks.live++
			}
		}
	}
	return ks
}

// count counts the keys reaching an account with the links ls. A link to a
// key that is not in the set does not count.
func (ks keySet) count(ls []client.Link) (active, total int) {
	all := map[client.PublicKeyId]bool{}
	live := map[client.PublicKeyId]bool{}
	for _, l := range ls {
		k, ok := ks.byID[l.PublicKeyId]
		if !ok {
			continue
		}
		if !k.IsGlobal {
			all[k.Id] = true
		}
		liveGlobal := k.IsGlobal && !links.Expired(k.ExpiresAt, ks.now)
		if !liveGlobal && !links.Expired(l.ExpiresAt, ks.now) {
			live[k.Id] = true
		}
	}
	return ks.live + len(live), ks.global + len(all)
}

func (s *store) keyLabel(id client.PublicKeyId) string {
	pks, _ := s.cached()
	if i := slices.IndexFunc(pks, func(k client.PublicKey) bool { return k.Id == id }); i >= 0 {
		return keyLabel(pks[i])
	}
	return fmt.Sprintf("#%d", id)
}

func keyLabel(k client.PublicKey) string {
	if k.Description != "" {
		return fmt.Sprintf("%s - %s (%s)", k.Comment, k.Description, k.Algorithm)
	}
	return fmt.Sprintf("%s (%s)", k.Comment, k.Algorithm)
}

// record is a with its links ls; ks are the keys of the same load.
func (s *store) record(a client.Account, ls []client.Link, ks keySet) record {
	chips := make([]keyChip, len(ls))
	for i, l := range ls {
		chips[i] = keyChip{l.PublicKeyId, s.keyLabel(l.PublicKeyId), l.ExpiresAt}
	}
	active, total := ks.count(ls)
	return record{a, false, chips, active, total}
}

func (s *store) update(ctx context.Context, id client.AccountId, d updateData) (r record, err error) {
	err = s.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		a, err := cl.UpdateAccount(ctx, id, d.Username, d.Host, d.Port, d.Description, d.Connector.Key, d.Connector.Secret)
		if err != nil {
			return err
		}
		old, err := cl.ListLinksForAccount(ctx, id, true)
		if err != nil {
			return err
		}
		if err := syncLinks(ctx, cl, id, old, d.Keys); err != nil {
			return err
		}
		// built without reading back: the list reloads after a change
		// (ReloadAfterChange) and takes only the id, the rest is what it
		// would show without reloading
		ls := make([]client.Link, len(d.Keys))
		for i, ch := range d.Keys {
			ls[i] = client.Link{id, ch.ID, ch.Expires}
		}
		pks, _ := s.cached()
		r = s.record(a, ls, newKeySet(pks, time.Now()))
		return nil
	})
	return r, err
}

// syncLinks turns the links old of account into want.
func syncLinks(ctx context.Context, cl client.Client, account client.AccountId, old []client.Link, want []keyChip) error {
	had := make([]keyChip, len(old))
	for i, l := range old {
		had[i] = keyChip{l.PublicKeyId, "", l.ExpiresAt}
	}
	var changes []client.LinkChange
	collect := func(kind client.LinkChangeKind) func(client.PublicKeyId, time.Time) error {
		return func(k client.PublicKeyId, expires time.Time) error {
			changes = append(changes, client.LinkChange{kind, account, k, expires})
			return nil
		}
	}
	err := links.Sync(had, want, links.Changes[client.PublicKeyId]{
		Create: collect(client.LinkCreate),
		Update: collect(client.LinkUpdate),
		Delete: func(k client.PublicKeyId) error { return collect(client.LinkDelete)(k, time.Time{}) },
	})
	if err != nil || len(changes) == 0 {
		return err
	}
	return cl.ChangeLinks(ctx, changes...)
}

// openKeys edits the keys linked to r on a checkbox page. Global keys reach
// every account anyway and are left out.
func (s *store) openKeys(c *kit.Ctx, r record) tea.Cmd {
	a := r.account
	load := func(ctx context.Context) ([]links.Option, error) {
		pks, err := s.cl.ListPublicKeys(ctx)
		if err != nil {
			return nil, err
		}
		ls, err := s.cl.ListLinksForAccount(ctx, a.Id, true)
		if err != nil {
			return nil, err
		}
		var options []links.Option
		for _, k := range pks {
			if !k.IsGlobal {
				linked := slices.ContainsFunc(ls, func(l client.Link) bool { return l.PublicKeyId == k.Id })
				options = append(options, links.Option{int(k.Id), keyLabel(k), linked})
			}
		}
		return options, nil
	}
	apply := func(ctx context.Context, add, remove []int) error {
		var changes []client.LinkChange
		for _, id := range add {
			changes = append(changes, client.LinkChange{client.LinkCreate, a.Id, client.PublicKeyId(id), time.Time{}})
		}
		for _, id := range remove {
			changes = append(changes, client.LinkChange{client.LinkDelete, a.Id, client.PublicKeyId(id), time.Time{}})
		}
		if len(changes) == 0 {
			return nil
		}
		return s.cl.ChangeLinks(ctx, changes...)
	}
	return links.Open(c, i18n.Text("link_select.keys_title", a.String()), i18n.Text("link_select.keys_intro"),
		i18n.Text("account.no_keys"), load, apply, func() tea.Cmd { return changed(c) })
}

func ratio(active, total int) string { return fmt.Sprintf("%d/%d", active, total) }

func check(on bool) string {
	if on {
		return "✓"
	}
	return ""
}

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
	flag := func(title string, width int, on func(r record) bool) widget.Column[record] {
		return widget.Column[record]{i18n.Text(title), width, func(r record) string { return check(on(r)) }, widget.CompareBool(on)}
	}
	return []widget.Column[record]{
		text("account.col_username", 0, func(r record) string { return r.account.Username }),
		text("account.col_host", 0, func(r record) string { return r.account.Host }),
		{i18n.Text("account.col_port"), 6, func(r record) string { return fmt.Sprint(r.account.Port) }, widget.CompareBy(func(r record) int { return r.account.Port })},
		text("account.col_description", 0, func(r record) string { return r.account.Description }),
		text("account.col_connector", 10, func(r record) string { return r.account.Connector }),
		flag("account.col_active", 7, func(r record) bool { return r.account.IsActive }),
		flag("account.col_dirty", 7, func(r record) bool { return r.dirty }),
		{i18n.Text("account.col_links"), 0, func(r record) string { return ratio(activeLinks(r), len(r.links)) }, widget.CompareBy(activeLinks)},
		{i18n.Text("account.col_public_keys"), 0, func(r record) string { return ratio(r.activeKeys, r.totalKeys) },
			widget.CompareBy(func(r record) int { return r.activeKeys })},
	}
}
