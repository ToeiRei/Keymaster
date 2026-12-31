// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package publickey is the public key list: create from an authorized_keys
// line, edit with its tags, duplicate and delete, and an action menu to
// deploy to or verify the accounts the keys reach, to change tags and to
// show keys.
package publickey

import (
	"context"
	"fmt"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/links"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

type record struct {
	key client.PublicKey
	ruleset.Reach
}

// store loads and saves public keys. It keeps the accounts of the last load
// for the deploy menu.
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
		Columns(columns(&k.meta)...).
		Create(crud.CreateForm(k.createRows, k.create).Duplicate(duplicate).Confirm(confirmKey)).
		Update(crud.UpdateForm(k.updateRows, toUpdate, k.update).Hold(k.hold)).
		Delete(func(ctx context.Context, id client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, id) }).
		DeleteMany(func(ctx context.Context, ids []client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, ids...) }).
		Multi().
		Actions(crud.One(i18n.Text("public_key.btn_links"), links.Key(), k.links)).
		Search().
		Filters(crud.FlagFilter(i18n.Text("public_key.col_global"), func(r record) bool { return r.AllAccounts })).
		Groupings(tags.Groupings(&k.meta, func(r record) []string { return r.key.Tags })...).
		Menu(
			crud.Many(i18n.Text("public_key.btn_deploy"), key.Binding{}, k.runOn(deploy.Deploy)),
			crud.Many(i18n.Text("public_key.btn_verify"), key.Binding{}, k.runOn(deploy.Verify)),
			tags.Change(&k.meta, tags.Tagger[record, client.PublicKeyId]{
				Id:     func(r record) client.PublicKeyId { return r.key.Id },
				Tags:   func(r record) []string { return r.key.Tags },
				Change: cl.ChangeKeyTags,
			}, crud.Reload),
			crud.Many(i18n.Text("public_key.btn_show"), key.Binding{}, k.showKeys),
		).
		ReloadAfterChange()
}

// links opens the accounts the key goes to.
func (k *store) links(c *kit.Ctx, r record) tea.Cmd {
	return links.Accounts(c, k.cl, r.key, func() tea.Cmd {
		return tea.Batch(crud.Reload(c), c.Emit(dashboard.Reload{}))
	})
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
	reaches := ruleset.Reaches(client.AccessData{pks, rules}, accounts, time.Now())
	records := make([]record, len(pks))
	for i, pk := range pks {
		records[i] = record{pk, reaches[pk.Id]}
	}
	return records, nil
}

func (k *store) create(ctx context.Context, d createData) (record, error) {
	comment := d.Comment
	if comment == "" {
		comment = d.Key.Comment
	}
	pk, err := k.cl.AddPublicKey(ctx, client.NewPublicKey{d.Key.Algorithm, d.Key.Data, comment, d.Description, d.ExpiresAt, d.Tags, false})
	// the list reloads after a change and takes only the id
	return record{pk, ruleset.Reach{}}, err
}

func (k *store) update(ctx context.Context, id client.PublicKeyId, d updateData) (record, error) {
	pk, err := k.cl.EditPublicKey(ctx, id, d.Comment, d.Description, d.ExpiresAt, d.Tags)
	return record{pk, ruleset.Reach{}}, err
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
		if r.AllAccounts {
			return "✓"
		}
		return ""
	}
	return []widget.Column[record]{
		widget.TextColumn(i18n.Text("public_key.col_comment"), widget.AutoWidth(), func(r record) string { return r.key.Comment }),
		widget.TextColumn(i18n.Text("public_key.col_description"), widget.AutoWidth(), func(r record) string { return r.key.Description }),
		{i18n.Text("public_key.col_global"), layout.Fit().Shrink(), allAccounts, widget.CompareBool(func(r record) bool { return r.AllAccounts }), nil},
		{i18n.Text("public_key.col_expires_at"), layout.Fit(), func(r record) string { return widget.FormatTime(r.key.ExpiresAt) }, compareExpiry, nil},
		AlgorithmColumn(func(r record) string { return r.key.Algorithm }),
		tags.Column(meta, func(r record) []string { return r.key.Tags }),
		{i18n.Text("public_key.col_rules"), layout.Fit().Shrink(), func(r record) string { return ratio(r.ActiveRules, r.TotalRules) },
			widget.CompareBy(func(r record) int { return r.ActiveRules }), nil},
		{i18n.Text("public_key.col_accounts"), layout.Fit().Shrink(), func(r record) string { return ratio(r.ActiveAccounts, r.TotalAccounts) },
			widget.CompareBy(func(r record) int { return r.ActiveAccounts }), nil},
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
