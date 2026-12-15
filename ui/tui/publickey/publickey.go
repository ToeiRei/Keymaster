// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package publickey is the public key list: create from an authorized_keys
// line, edit with its tags, duplicate and delete, and an action menu to
// deploy to or verify the accounts the keys reach, to change tags and to
// show and copy a key.
package publickey

import (
	"context"
	"fmt"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

type record struct {
	key client.PublicKey
	// an unexpired rule gives the key to all accounts
	allAccounts bool
	// rules naming the key, unexpired and all
	activeRules, totalRules int
	// accounts the key gives access to through rules
	activeAccounts, totalAccounts int
	// reached are the accounts the key gives access to, expired ones included
	reached []client.AccountId
}

// store loads and saves public keys. It keeps the accounts of the last load
// for the deploy menu.
type store struct {
	cl       client.Client
	copy     func(string) error
	meta     tags.Meta
	mu       sync.Mutex
	accounts []client.Account
}

// New is the public key list; copy puts a key on the clipboard.
func New(cl client.Client, copy func(string) error) *crud.List[record, client.PublicKeyId] {
	k := &store{cl: cl, copy: copy}
	return crud.New(i18n.Text("public_key.entity_singular"), i18n.Text("public_key.entity_plural"),
		func(r record) client.PublicKeyId { return r.key.Id }, k.list).
		Columns(columns(&k.meta)...).
		Create(crud.CreateForm(k.createRows, k.create).Duplicate(duplicate).Confirm(confirmKey)).
		Update(crud.UpdateForm(k.updateRows, toUpdate, k.update)).
		Delete(func(ctx context.Context, id client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, id) }).
		DeleteMany(func(ctx context.Context, ids []client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, ids...) }).
		Multi().
		Search().
		Filters(crud.FlagFilter(i18n.Text("public_key.col_global"), func(r record) bool { return r.allAccounts })).
		Groupings(tags.Groupings(&k.meta, func(r record) []string { return r.key.Tags })...).
		Menu(
			crud.Many(i18n.Text("public_key.btn_deploy"), key.Binding{}, k.runOn(deploy.Deploy)),
			crud.Many(i18n.Text("public_key.btn_verify"), key.Binding{}, k.runOn(deploy.Verify)),
			tags.Change(cl, &k.meta, tags.Tagger[record, client.PublicKeyId]{
				Id:   func(r record) client.PublicKeyId { return r.key.Id },
				Tags: func(r record) []string { return r.key.Tags },
				Current: func(ctx context.Context, cl client.Client) (map[client.PublicKeyId][]string, error) {
					pks, err := cl.ListPublicKeys(ctx)
					current := make(map[client.PublicKeyId][]string, len(pks))
					for _, pk := range pks {
						current[pk.Id] = pk.Tags
					}
					return current, err
				},
				Set: func(ctx context.Context, cl client.Client, id client.PublicKeyId, tags []string) error {
					return cl.SetPublicKeyTags(ctx, id, tags)
				},
			}, crud.Reload),
			crud.One(i18n.Text("public_key.btn_show"), key.Binding{}, k.showKey),
		).
		ReloadAfterChange()
}

func (k *store) knownAccounts() []client.Account {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.accounts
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
	rules, err := k.cl.ListRules(ctx, true)
	if err != nil {
		return nil, err
	}
	tagList, err := k.cl.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	k.meta.Set(tagList)
	now := time.Now()
	active, reached := reach(client.AccessData{pks, rules}, accounts, now)
	records := make([]record, len(pks))
	for i, pk := range pks {
		activeRules, totalRules := ruleset.Count(rules, now, func(r client.Rule) bool { return r.MatchesKey(pk) })
		records[i] = record{pk, ruleset.AllAccounts(rules, pk, now), activeRules, totalRules, active[pk.Id], len(reached[pk.Id]), reached[pk.Id]}
	}
	return records, nil
}

// reach resolves which accounts each key gives access to, as
// ListKeyAccounts does: active counts them without expired keys
// and rules, reached lists them with.
func reach(data client.AccessData, accounts []client.Account, now time.Time) (map[client.PublicKeyId]int, map[client.PublicKeyId][]client.AccountId) {
	active := map[client.PublicKeyId]int{}
	for _, access := range client.ResolveAccess(data, accounts, now, false) {
		for _, a := range access {
			active[a.PublicKey.Id]++
		}
	}
	reached := map[client.PublicKeyId][]client.AccountId{}
	all := client.ResolveAccess(data, accounts, now, true)
	for _, acc := range accounts {
		for _, a := range all[acc.Id] {
			reached[a.PublicKey.Id] = append(reached[a.PublicKey.Id], acc.Id)
		}
	}
	return active, reached
}
func (k *store) create(ctx context.Context, d createData) (record, error) {
	comment := d.Comment
	if comment == "" {
		comment = d.Key.Comment
	}
	var r record
	err := k.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		pk, err := cl.CreatePublicKey(ctx, d.Key.Algorithm+" "+d.Key.Data, comment, d.Description, d.ExpiresAt)
		if err != nil {
			return err
		}
		if len(d.Tags) > 0 {
			if err := cl.SetPublicKeyTags(ctx, pk.Id, d.Tags); err != nil {
				return err
			}
		}
		r = record{pk, false, 0, 0, 0, 0, nil} // the list reloads after a change and takes only the id
		return nil
	})
	return r, err
}

func (k *store) update(ctx context.Context, id client.PublicKeyId, d updateData) (record, error) {
	var r record
	err := k.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		pk, err := cl.UpdatePublicKey(ctx, id, d.Comment, d.Description, d.ExpiresAt)
		if err != nil {
			return err
		}
		if err := cl.SetPublicKeyTags(ctx, id, d.Tags); err != nil {
			return err
		}
		r = record{pk, false, 0, 0, 0, 0, nil} // the list reloads after a change and takes only the id
		return nil
	})
	return r, err
}

func ratio(active, total int) string { return fmt.Sprintf("%d/%d", active, total) }

// AlgorithmColumn shows key types; they are cut at a fixed width, so a long
// FIDO or certificate type does not squeeze the other columns.
func AlgorithmColumn[R any](algorithm func(R) string) widget.Column[R] {
	// "Algorithmus" and the sort arrow
	return widget.TextColumn(i18n.Text("public_key.col_algorithm"), layout.Fixed(13), algorithm)
}

func columns(meta *tags.Meta) []widget.Column[record] {
	allAccounts := func(r record) string {
		if r.allAccounts {
			return "✓"
		}
		return ""
	}
	return []widget.Column[record]{
		widget.TextColumn(i18n.Text("public_key.col_comment"), widget.AutoWidth(), func(r record) string { return r.key.Comment }),
		widget.TextColumn(i18n.Text("public_key.col_description"), widget.AutoWidth(), func(r record) string { return r.key.Description }),
		{i18n.Text("public_key.col_global"), layout.Fit().Shrink(), allAccounts, widget.CompareBool(func(r record) bool { return r.allAccounts }), nil},
		{i18n.Text("public_key.col_expires_at"), layout.Fit(), func(r record) string { return widget.FormatTime(r.key.ExpiresAt) }, compareExpiry, nil},
		AlgorithmColumn(func(r record) string { return r.key.Algorithm }),
		tags.Column(meta, func(r record) []string { return r.key.Tags }),
		{i18n.Text("public_key.col_rules"), layout.Fit().Shrink(), func(r record) string { return ratio(r.activeRules, r.totalRules) },
			widget.CompareBy(func(r record) int { return r.activeRules }), nil},
		{i18n.Text("public_key.col_accounts"), layout.Fit().Shrink(), func(r record) string { return ratio(r.activeAccounts, r.totalAccounts) },
			widget.CompareBy(func(r record) int { return r.activeAccounts }), nil},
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
