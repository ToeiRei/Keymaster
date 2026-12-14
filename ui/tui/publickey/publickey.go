// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package publickey is the public key list: create from an authorized_keys
// line, edit (including the accounts a key is linked to), duplicate and
// delete, and an action menu to make keys global or not and to deploy to or
// verify the accounts they reach.
package publickey

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/links"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

type record struct {
	key   client.PublicKey
	links []accountChip
	// accounts the key gives access to through links and rules
	activeAccounts, totalAccounts int
	// reached are the accounts the key gives access to, expired ones included
	reached []client.AccountId
}

// store loads and saves public keys. It keeps the accounts of the last load
// for the account chips.
type store struct {
	cl       client.Client
	meta     tags.Meta
	mu       sync.Mutex
	accounts []client.Account
}

// New is the public key list.
func New(cl client.Client) *crud.List[record, client.PublicKeyId] {
	k := &store{cl: cl}
	return crud.New(i18n.Text("public_key.entity_singular"), i18n.Text("public_key.entity_plural"),
		func(r record) client.PublicKeyId { return r.key.Id }, k.list).
		Columns(columns()...).
		Create(crud.CreateForm(k.createRows, k.create).Duplicate(duplicate).Confirm(confirmKey)).
		Update(crud.UpdateForm(k.updateRows, toUpdate, k.update)).
		Delete(func(ctx context.Context, id client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, id) }).
		DeleteMany(func(ctx context.Context, ids []client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, ids...) }).
		Multi().
		Search().
		Filters(crud.FlagFilter(i18n.Text("public_key.col_global"), func(r record) bool { return r.key.AllAccounts })).
		Groupings(tags.Groupings(&k.meta, func(r record) []string { return r.key.Tags })...).
		Menu(
			crud.Many(i18n.Text("public_key.btn_global_on"), key.Binding{}, k.setGlobal(true)),
			crud.Many(i18n.Text("public_key.btn_global_off"), key.Binding{}, k.setGlobal(false)),
			crud.Many(i18n.Text("public_key.btn_deploy"), key.Binding{}, k.runOn(deploy.Deploy)),
			crud.Many(i18n.Text("public_key.btn_verify"), key.Binding{}, k.runOn(deploy.Verify)),
		).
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
	rules, err := k.cl.ListRules(ctx, true)
	if err != nil {
		return nil, err
	}
	tagList, err := k.cl.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	k.meta.Set(tagList)
	linksByKey := make(map[client.PublicKeyId][]client.Link)
	for _, link := range allLinks {
		linksByKey[link.PublicKeyId] = append(linksByKey[link.PublicKeyId], link)
	}
	active, reached := reach(client.AccessData{Keys: pks, Links: allLinks, Rules: rules}, accounts, time.Now())
	records := make([]record, len(pks))
	for i, pk := range pks {
		records[i] = k.record(pk, linksByKey[pk.Id], active[pk.Id], reached[pk.Id])
	}
	return records, nil
}

// record is pk with its links ls, the number of accounts it reaches now and
// the accounts it reaches with expired ones.
func (k *store) record(pk client.PublicKey, ls []client.Link, active int, reached []client.AccountId) record {
	chips := make([]accountChip, len(ls))
	for i, l := range ls {
		chips[i] = accountChip{l.AccountId, k.label(l.AccountId), l.ExpiresAt}
	}
	return record{pk, chips, active, len(reached), reached}
}

// reach resolves which accounts each key gives access to, as
// ListAccountsLinkedToPublicKey does: active counts them without expired keys,
// links and rules, reached lists them with.
func reach(data client.AccessData, accounts []client.Account, now time.Time) (active map[client.PublicKeyId]int, reached map[client.PublicKeyId][]client.AccountId) {
	data.AccountTags = make(map[client.AccountId][]string, len(accounts))
	ids := make([]client.AccountId, len(accounts))
	for i, a := range accounts {
		ids[i] = a.Id
		data.AccountTags[a.Id] = a.Tags
	}
	active = map[client.PublicKeyId]int{}
	for _, access := range client.ResolveAccess(data, ids, now, false) {
		for _, a := range access {
			active[a.PublicKey.Id]++
		}
	}
	reached = map[client.PublicKeyId][]client.AccountId{}
	all := client.ResolveAccess(data, ids, now, true)
	for _, id := range ids {
		for _, a := range all[id] {
			reached[a.PublicKey.Id] = append(reached[a.PublicKey.Id], id)
		}
	}
	return active, reached
}
func (k *store) create(ctx context.Context, d createData) (r record, err error) {
	comment := d.Comment
	if comment == "" {
		comment = d.Key.Comment
	}
	err = k.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		pk, err := cl.CreatePublicKey(ctx, d.Key.Algorithm+" "+d.Key.Data, comment, d.Description, d.ExpiresAt)
		if err != nil {
			return err
		}
		if d.IsGlobal {
			if err := cl.SetPublicKeyAllAccounts(ctx, pk.Id, true); err != nil {
				return err
			}
		}
		if len(d.Tags) > 0 {
			if err := cl.SetPublicKeyTags(ctx, pk.Id, d.Tags); err != nil {
				return err
			}
		}
		if len(d.Accounts) > 0 {
			if err := cl.SetLinksForPublicKey(ctx, pk.Id, links.Expiries(d.Accounts)); err != nil {
				return err
			}
		}
		r = record{pk, nil, 0, 0, nil} // the list reloads after a change and takes only the id
		return nil
	})
	return r, err
}

func (k *store) update(ctx context.Context, id client.PublicKeyId, d updateData) (r record, err error) {
	err = k.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		pk, err := cl.UpdatePublicKey(ctx, id, d.Comment, d.Description, d.ExpiresAt)
		if err != nil {
			return err
		}
		if err := cl.SetPublicKeyTags(ctx, id, d.Tags); err != nil {
			return err
		}
		// only on a change: switching it on again would lift an expired rule
		if pk.AllAccounts != d.IsGlobal {
			if err := cl.SetPublicKeyAllAccounts(ctx, id, d.IsGlobal); err != nil {
				return err
			}
		}
		if err := cl.SetLinksForPublicKey(ctx, id, links.Expiries(d.Accounts)); err != nil {
			return err
		}
		r = record{pk, nil, 0, 0, nil} // the list reloads after a change and takes only the id
		return nil
	})
	return r, err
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
		if r.key.AllAccounts {
			return "✓"
		}
		return ""
	}
	return []widget.Column[record]{
		text("public_key.col_comment", 0, func(r record) string { return r.key.Comment }),
		text("public_key.col_description", 0, func(r record) string { return r.key.Description }),
		{i18n.Text("public_key.col_global"), 7, global, widget.CompareBool(func(r record) bool { return r.key.AllAccounts })},
		{i18n.Text("public_key.col_expires_at"), 17, func(r record) string { return links.FormatTime(r.key.ExpiresAt) }, compareExpiry},
		text("public_key.col_algorithm", 12, func(r record) string { return r.key.Algorithm }),
		text("tags.col", 0, func(r record) string { return tags.Text(r.key.Tags) }),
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
