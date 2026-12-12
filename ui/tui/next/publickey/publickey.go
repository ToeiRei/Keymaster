// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package publickey is the public key list with create, edit, import and
// the hosts a key is linked to.
package publickey

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/next/links"
	"github.com/toeirei/keymaster/v2/util/slicest"
)

type record struct {
	key                         client.PublicKey
	activeLinks, activeAccounts int
	totalLinks, totalAccounts   int
}

type createData struct {
	Algorithm   string    `form:"algorithm"`
	Data        string    `form:"data"`
	Comment     string    `form:"comment"`
	Description string    `form:"description"`
	IsGlobal    bool      `form:"is_global"`
	ExpiresAt   time.Time `form:"expires_at"`
}

type updateData struct {
	Comment     string    `form:"comment"`
	Description string    `form:"description"`
	IsGlobal    bool      `form:"is_global"`
	ExpiresAt   time.Time `form:"expires_at"`
}

type importData struct {
	Key string `form:"key"`
}

func toRecord(ctx context.Context, cl client.Client, k client.PublicKey) (record, error) {
	activeLinks, err := cl.ListLinksForPublicKey(ctx, k.Id, false)
	if err != nil {
		return record{}, err
	}
	activeAccounts, err := cl.ListAccountsLinkedToPublicKey(ctx, k.Id, false)
	if err != nil {
		return record{}, err
	}
	allLinks, err := cl.ListLinksForPublicKey(ctx, k.Id, true)
	if err != nil {
		return record{}, err
	}
	allAccounts, err := cl.ListAccountsLinkedToPublicKey(ctx, k.Id, true)
	if err != nil {
		return record{}, err
	}
	return record{k, len(activeLinks), len(activeAccounts), len(allLinks), len(allAccounts)}, nil
}

// New is the public key list.
func New(cl client.Client) *crud.List[record, client.PublicKeyId] {
	list := func(ctx context.Context) ([]record, error) {
		ks, err := cl.ListPublicKeys(ctx)
		if err != nil {
			return nil, err
		}
		return slicest.MapX(ks, func(k client.PublicKey) (record, error) { return toRecord(ctx, cl, k) })
	}
	create := func(ctx context.Context, d createData) (r record, err error) {
		err = cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
			k, err := cl.CreatePublicKey(ctx, d.Algorithm+" "+d.Data, d.Comment, d.Description, d.IsGlobal, d.ExpiresAt)
			if err != nil {
				return err
			}
			r, err = toRecord(ctx, cl, k)
			return err
		})
		return r, err
	}
	update := func(ctx context.Context, id client.PublicKeyId, d updateData) (r record, err error) {
		err = cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
			k, err := cl.UpdatePublicKey(ctx, id, d.Comment, d.Description, d.IsGlobal, d.ExpiresAt)
			if err != nil {
				return err
			}
			r, err = toRecord(ctx, cl, k)
			return err
		})
		return r, err
	}
	toUpdate := func(r record) updateData {
		k := r.key
		return updateData{k.Comment, k.Description, k.IsGlobal, k.ExpiresAt}
	}
	duplicate := func(r record) createData {
		k := r.key
		return createData{k.Algorithm, k.Data, k.Comment, k.Description, k.IsGlobal, k.ExpiresAt}
	}
	hosts := key.NewBinding(key.WithKeys("h"), key.WithHelp("h", i18n.T("keys.hosts")))

	return crud.New(i18n.Text("public_key.entity_singular"), i18n.Text("public_key.entity_plural"),
		func(r record) client.PublicKeyId { return r.key.Id }, list).
		Columns(columns()...).
		Create(crud.CreateForm(createRows, create).Duplicate(duplicate)).
		Update(crud.UpdateForm(updateRows, toUpdate, update)).
		Delete(func(ctx context.Context, id client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, id) }).
		DeleteMany(func(ctx context.Context, ids []client.PublicKeyId) error { return cl.DeletePublicKeys(ctx, ids...) }).
		Multi().
		Search().
		Filters(crud.FlagFilter(i18n.Text("public_key.col_global"), func(r record) bool { return r.key.IsGlobal })).
		Actions(crud.One(i18n.Text("public_key.btn_hosts"), hosts, func(c *kit.Ctx, r record) tea.Cmd {
			return openHosts(c, cl, r.key)
		})).
		ReloadAfterChange()
}

func expiry(t time.Time) string {
	if t.IsZero() {
		return i18n.T("crud.never")
	}
	return t.Local().Format("2006-01-02 15:04")
}

// ratio is active/total.
func ratio(active, total int) string { return fmt.Sprintf("%d/%d", active, total) }

func columns() []widget.Column[record] {
	return []widget.Column[record]{
		{i18n.Text("public_key.col_comment"), 0, func(r record) string { return r.key.Comment }, widget.CompareText(func(r record) string { return r.key.Comment })},
		{i18n.Text("public_key.col_description"), 0, func(r record) string { return r.key.Description }, widget.CompareText(func(r record) string { return r.key.Description })},
		{i18n.Text("public_key.col_global"), 7, func(r record) string {
			if r.key.IsGlobal {
				return "✓"
			}
			return ""
		}, widget.CompareBool(func(r record) bool { return r.key.IsGlobal })},
		{i18n.Text("public_key.col_expires_at"), 17, func(r record) string { return expiry(r.key.ExpiresAt) }, compareExpiry},
		{i18n.Text("public_key.col_algorithm"), 12, func(r record) string { return r.key.Algorithm }, widget.CompareText(func(r record) string { return r.key.Algorithm })},
		{i18n.Text("public_key.col_links"), 0, func(r record) string { return ratio(r.activeLinks, r.totalLinks) }, widget.CompareBy(func(r record) int { return r.activeLinks })},
		{i18n.Text("public_key.col_accounts"), 0, func(r record) string { return ratio(r.activeAccounts, r.totalAccounts) }, widget.CompareBy(func(r record) int { return r.activeAccounts })},
	}
}

// compareExpiry sorts keys that never expire last.
func compareExpiry(a, b record) int {
	ta, tb := a.key.ExpiresAt, b.key.ExpiresAt
	switch {
	case ta.IsZero() && tb.IsZero():
		return 0
	case ta.IsZero():
		return 1
	case tb.IsZero():
		return -1
	}
	return ta.Compare(tb)
}

func commonRows() []form.Part {
	return []form.Part{
		form.NewText("comment", i18n.Text("public_key.form.comment_label")).Placeholder(i18n.Text("public_key.form.comment_placeholder")),
		form.NewText("description", i18n.Text("public_key.form.description_label")).Placeholder(i18n.Text("public_key.form.description_placeholder")),
	}
}

func tailRows() []form.Part {
	return []form.Part{
		form.NewCheckbox("is_global", i18n.Text("public_key.form.global_label")),
		form.NewDateTime("expires_at", i18n.Text("public_key.form.expires_at_label")),
	}
}

func createRows() []form.Part {
	rows := []form.Part{form.Row(form.NewButton(i18n.Text("public_key.import"), openImport, importKey()))}
	rows = append(rows, commonRows()...)
	rows = append(rows,
		form.NewText("algorithm", i18n.Text("public_key.form.algorithm_label")).Placeholder(i18n.Text("public_key.form.algorithm_placeholder")),
		form.NewText("data", i18n.Text("public_key.form.data_label")).Placeholder(i18n.Text("public_key.form.data_placeholder")),
	)
	return append(rows, tailRows()...)
}

func importKey() key.Binding {
	return key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", i18n.T("keys.import")))
}

func updateRows() []form.Part { return append(commonRows(), tailRows()...) }

// parseKey splits an authorized_keys line: algorithm, data and an optional
// comment, which may contain spaces.
func parseKey(line string) (algorithm, data, comment string, err error) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", "", errors.New(i18n.T("public_key.parse_error"))
	}
	return fields[0], fields[1], strings.Join(fields[2:], " "), nil
}

// openImport asks for a key line and fills the create form c belongs to.
func openImport(target *kit.Ctx) tea.Cmd {
	f := form.New[importData](
		form.NewText("key", i18n.Text("public_key.import_label")).Placeholder(i18n.Text("public_key.import_placeholder")),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("public_key.import"), form.Do(form.Submit), keys.Save()),
		),
	)
	f.WindowTitle(i18n.Text("public_key.import")).
		Compact().
		DiscardGuard(crud.DiscardGuard).
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, d importData, err error) tea.Cmd {
			if err == nil {
				var algorithm, data, comment string
				if algorithm, data, comment, err = parseKey(d.Key); err == nil {
					values := map[string]any{"algorithm": algorithm, "data": data}
					if comment != "" {
						values["comment"] = comment
					}
					c.Close()
					form.SetValues(target, values)
					return nil
				}
			}
			message.Open(c, message.Error, i18n.Text("public_key.import_error", err), nil)
			return nil
		})
	target.Open(f)
	return nil
}

func openHosts(c *kit.Ctx, cl client.Client, k client.PublicKey) tea.Cmd {
	load := func(ctx context.Context) ([]links.Option, error) {
		accounts, err := cl.ListAccounts(ctx)
		if err != nil {
			return nil, err
		}
		ls, err := cl.ListLinksForPublicKey(ctx, k.Id, true)
		if err != nil {
			return nil, err
		}
		linked := map[client.AccountId]bool{}
		for _, l := range ls {
			linked[l.AccountId] = true
		}
		return slicest.Map(accounts, func(a client.Account) links.Option {
			return links.Option{int(a.Id), a.String(), linked[a.Id]}
		}), nil
	}
	apply := func(ctx context.Context, add, remove []int) error {
		return cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
			for _, id := range add {
				if _, err := cl.CreateLink(ctx, client.AccountId(id), k.Id, time.Time{}); err != nil {
					return err
				}
			}
			for _, id := range remove {
				if err := cl.DeleteLink(ctx, client.AccountId(id), k.Id); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return links.Open(c, i18n.Text("link_select.hosts_title", k.Comment), i18n.Text("link_select.hosts_intro"),
		load, apply, func() tea.Cmd { return crud.Reload(c) })
}
