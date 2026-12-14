// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package account is the account list: onboarding a host, editing an
// account with its connector secret and public keys, and an action menu to
// deploy, verify, rotate the system key, (de)activate and transfer;
// deleting decommissions.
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
	"github.com/toeirei/keymaster/v2/ui/tui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/links"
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
	return crud.New(i18n.Text("account.entity_singular"), i18n.Text("account.entity_plural"),
		func(r record) client.AccountId { return r.account.Id }, s.list).
		Columns(columns()...).
		Update(crud.UpdateForm(s.rows, toUpdate, s.update)).
		Search().
		Filters(
			crud.FlagFilter(i18n.Text("account.col_dirty"), func(r record) bool { return r.dirty }),
			crud.FlagFilter(i18n.Text("account.inactive"), func(r record) bool { return !r.account.IsActive }),
		).
		Multi().
		Actions(
			crud.Always[record](i18n.Text("account.btn_add"), keys.Create(), s.onboard),
			crud.Many(i18n.Text("crud.delete"), keys.Delete(), s.confirmDecommission),
		).
		Menu(
			crud.Many(i18n.Text("account.btn_deploy"), key.Binding{}, s.runOn(deploy.Deploy)),
			crud.Many(i18n.Text("account.btn_verify"), key.Binding{}, s.runOn(deploy.Verify)),
			crud.Many(i18n.Text("account.btn_rotate"), key.Binding{}, s.rotate),
			crud.Many(i18n.Text("account.btn_activate"), key.Binding{}, s.setActive(true)),
			crud.Many(i18n.Text("account.btn_deactivate"), key.Binding{}, s.setActive(false)),
			crud.One(i18n.Text("account.btn_transfer"), key.Binding{}, s.confirmTransfer),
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
		if err := cl.SetLinksForAccount(ctx, id, links.Expiries(d.Keys)); err != nil {
			return err
		}
		r = record{a, false, nil, 0, 0} // the list reloads after a change and takes only the id
		return nil
	})
	return r, err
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
