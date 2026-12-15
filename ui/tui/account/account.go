// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package account is the account list: onboarding a host, editing an
// account with its connector secret and tags, and an action menu to
// deploy, verify, rotate the system key, (de)activate, transfer and change
// tags;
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
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

type record struct {
	account client.Account
	dirty   bool
	// rules naming the account, unexpired and all
	activeRules, totalRules int
	// keys that can log in
	activeKeys, totalKeys int
}

// store loads and saves accounts. It keeps the connectors of the last load
// for the form.
type store struct {
	cl   client.Client
	copy func(string) error
	meta tags.Meta

	mu         sync.Mutex
	connectors []string
}

// New is the account list; copy puts a transfer key on the clipboard.
func New(cl client.Client, copy func(string) error) *crud.List[record, client.AccountId] {
	s := &store{cl: cl, copy: copy}
	return crud.New(i18n.Text("account.entity_singular"), i18n.Text("account.entity_plural"),
		func(r record) client.AccountId { return r.account.Id }, s.list).
		Columns(columns(&s.meta)...).
		Update(crud.UpdateForm(s.rows, toUpdate, s.update).Info(s.hostInfo)).
		Search().
		Filters(
			crud.FlagFilter(i18n.Text("account.col_dirty"), func(r record) bool { return r.dirty }),
			crud.FlagFilter(i18n.Text("account.inactive"), func(r record) bool { return !r.account.IsActive }),
		).
		Groupings(tags.Groupings(&s.meta, func(r record) []string { return r.account.Tags })...).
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
			crud.One(i18n.Text("account.btn_access"), key.Binding{}, s.showAccess),
			crud.One(i18n.Text("account.btn_probe"), key.Binding{}, s.probe),
			tags.Change(cl, &s.meta, tags.Tagger[record, client.AccountId]{
				Id:   func(r record) client.AccountId { return r.account.Id },
				Tags: func(r record) []string { return r.account.Tags },
				Current: func(ctx context.Context, cl client.Client) (map[client.AccountId][]string, error) {
					accounts, err := cl.ListAccounts(ctx)
					current := make(map[client.AccountId][]string, len(accounts))
					for _, a := range accounts {
						current[a.Id] = a.Tags
					}
					return current, err
				},
				Set: func(ctx context.Context, cl client.Client, id client.AccountId, tags []string) error {
					return cl.SetAccountTags(ctx, id, tags)
				},
			}, changed),
		).
		ReloadAfterChange()
}

// changed reloads the list c belongs to and the dashboard.
func changed(c *kit.Ctx) tea.Cmd { return tea.Batch(crud.Reload(c), c.Emit(dashboard.Reload{})) }

func (s *store) cached() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connectors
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
	s.connectors = connectors
	s.mu.Unlock()

	accounts, err := s.cl.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	dirty, err := s.cl.ListAccountsDirty(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := s.cl.ListRules(ctx, true)
	if err != nil {
		return nil, err
	}
	tagList, err := s.cl.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	s.meta.Set(tagList)
	data := client.AccessData{pks, rules}
	// the counts ListAccountKeys gives without and with expired keys
	now := time.Now()
	active, total := client.ResolveAccess(data, accounts, now, false), client.ResolveAccess(data, accounts, now, true)
	records := make([]record, len(accounts))
	for i, a := range accounts {
		activeRules, totalRules := ruleset.Count(rules, now, func(r client.Rule) bool { return r.MatchesAccount(a.Id, a.Tags) })
		isDirty := slices.ContainsFunc(dirty, func(d client.Account) bool { return d.Id == a.Id })
		records[i] = record{a, isDirty, activeRules, totalRules, len(active[a.Id]), len(total[a.Id])}
	}
	return records, nil
}

func (s *store) update(ctx context.Context, id client.AccountId, d updateData) (record, error) {
	var r record
	err := s.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
		a, err := cl.UpdateAccount(ctx, id, d.Username, d.Host, d.Port, d.Description, d.Connector.Key, d.Connector.Secret)
		if err != nil {
			return err
		}
		if err := cl.SetAccountTags(ctx, id, d.Tags); err != nil {
			return err
		}
		r = record{a, false, 0, 0, 0, 0} // the list reloads after a change and takes only the id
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

func columns(meta *tags.Meta) []widget.Column[record] {
	flag := func(title string, on func(r record) bool) widget.Column[record] {
		return widget.Column[record]{i18n.Text(title), layout.Fit().Shrink(), func(r record) string { return check(on(r)) }, widget.CompareBool(on), nil}
	}
	return []widget.Column[record]{
		widget.TextColumn(i18n.Text("account.col_username"), widget.AutoWidth(), func(r record) string { return r.account.Username }),
		// the host identifies the account: never cut it
		widget.TextColumn(i18n.Text("account.col_host"), layout.Fit(), func(r record) string { return r.account.Host }),
		{i18n.Text("account.col_port"), layout.Fit(), func(r record) string { return fmt.Sprint(r.account.Port) }, widget.CompareBy(func(r record) int { return r.account.Port }), nil},
		widget.TextColumn(i18n.Text("account.col_description"), widget.AutoWidth(), func(r record) string { return r.account.Description }),
		widget.TextColumn(i18n.Text("account.col_connector"), layout.Fit().Shrink(), func(r record) string { return r.account.Connector }),
		// only servers other than the usual one: OpenSSH hosts stay blank
		widget.TextColumn(i18n.Text("account.col_server"), layout.Fit().Shrink(), func(r record) string { return r.account.UnusualServer }),
		tags.Column(meta, func(r record) []string { return r.account.Tags }),
		flag("account.col_active", func(r record) bool { return r.account.IsActive }),
		flag("account.col_dirty", func(r record) bool { return r.dirty }),
		{i18n.Text("account.col_rules"), layout.Fit().Shrink(), func(r record) string { return ratio(r.activeRules, r.totalRules) },
			widget.CompareBy(func(r record) int { return r.activeRules }), nil},
		{i18n.Text("account.col_public_keys"), layout.Fit().Shrink(), func(r record) string { return ratio(r.activeKeys, r.totalKeys) },
			widget.CompareBy(func(r record) int { return r.activeKeys }), nil},
	}
}
