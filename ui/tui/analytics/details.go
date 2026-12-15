// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package analytics is the statistics section: each page groups accounts or
// keys by one property, and opening a row lists them with actions.
package analytics

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/dashboard"
	"github.com/toeirei/keymaster/v2/ui/tui/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
)

// snapshot is what the account pages group, read in one go.
type snapshot struct {
	accounts map[client.AccountId]client.Account
	health   []client.AccountHealth
	dirty    map[client.AccountId]bool
}

func load(ctx context.Context, cl client.Client) (snapshot, error) {
	accounts, err := cl.ListAccounts(ctx)
	if err != nil {
		return snapshot{}, err
	}
	health, err := cl.ListAccountHealth(ctx)
	if err != nil {
		return snapshot{}, err
	}
	dirty, err := cl.ListAccountsDirty(ctx)
	if err != nil {
		return snapshot{}, err
	}
	s := snapshot{map[client.AccountId]client.Account{}, health, map[client.AccountId]bool{}}
	for _, a := range accounts {
		s.accounts[a.Id] = a
	}
	for _, a := range dirty {
		s.dirty[a.Id] = true
	}
	return s, nil
}

// accountRow is one account of a details list; detail is what put it there.
type accountRow struct {
	account client.Account
	health  client.AccountHealth
	dirty   bool
	detail  string
}

// match picks the accounts of a details list and tells why, "" if obvious.
type match func(client.AccountHealth) (detail string, ok bool)

// openAccounts pushes the accounts match picks, with deploy, rotate and host
// info; withDetail adds the detail column.
func openAccounts(c *kit.Ctx, cl client.Client, title string, m match, withDetail bool) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	list := func(ctx context.Context) ([]accountRow, error) {
		s, err := load(ctx, cl)
		if err != nil {
			return nil, err
		}
		var rows []accountRow
		for _, h := range s.health {
			a, known := s.accounts[h.Account]
			if detail, ok := m(h); ok && known {
				rows = append(rows, accountRow{a, h, s.dirty[a.Id], detail})
			}
		}
		return rows, nil
	}
	l := crud.New(i18n.Text("account.entity_singular"), i18n.Text("analytics.accounts_title", title),
		func(r accountRow) client.AccountId { return r.account.Id }, list).
		Columns(accountColumns(withDetail)...).
		Search().
		Multi().
		Open(func(c *kit.Ctx, r accountRow) tea.Cmd { return showInfo(c, cl, r.account) }).
		Menu(
			crud.Many(i18n.Text("analytics.btn_deploy"), key.Binding{}, func(c *kit.Ctx, rs []accountRow) tea.Cmd {
				deploy.Run(c, deploy.Deploy, cl, rowAccounts(rs), func(id client.AccountId) bool { return dirtyIn(rs, id) }, func() tea.Cmd { return crud.Reload(c) })
				return nil
			}),
			crud.Many(i18n.Text("analytics.btn_rotate"), key.Binding{}, func(c *kit.Ctx, rs []accountRow) tea.Cmd {
				deploy.Rotate(c, cl, rowAccounts(rs), func() tea.Cmd { return changed(c) })
				return nil
			}),
		).
		ReloadAfterChange()
	router.Push(l)
	return nil
}

// changed reloads the list c belongs to and the dashboard.
func changed(c *kit.Ctx) tea.Cmd { return tea.Batch(crud.Reload(c), c.Emit(dashboard.Reload{})) }

func rowAccounts(rs []accountRow) []client.Account {
	as := make([]client.Account, len(rs))
	for i, r := range rs {
		as[i] = r.account
	}
	return as
}

func dirtyIn(rs []accountRow, id client.AccountId) bool {
	for _, r := range rs {
		if r.account.Id == id {
			return r.dirty
		}
	}
	return false
}

// showInfo shows what Keymaster knows about the account's host.
func showInfo(c *kit.Ctx, cl client.Client, a client.Account) tea.Cmd {
	var info []client.HostInfo
	work := func(ctx context.Context, _ progress.Report) error {
		var err error
		info, err = cl.AccountHostInfo(ctx, a.Id)
		return err
	}
	progress.New(progress.Spinner, i18n.Text("crud.loading", a.String()), work).Open(c, func(err error) tea.Cmd {
		lines := []string{a.String(), ""}
		switch {
		case err != nil:
			lines = append(lines, err.Error())
		case len(info) == 0:
			lines = append(lines, i18n.T("analytics.info_none"))
		}
		for _, i := range info {
			lines = append(lines, i18n.T("account.form.host_info_line", i.Label, i.Value))
		}
		message.Open(c, message.Info, i18n.RawText(strings.Join(lines, "\n")), nil)
		return nil
	})
	return nil
}

func accountColumns(withDetail bool) []widget.Column[accountRow] {
	cols := []widget.Column[accountRow]{
		widget.TextColumn(i18n.Text("analytics.col_account"), layout.Fit().Shrink(), func(r accountRow) string {
			return r.account.Username + "@" + r.account.Host
		}),
	}
	if withDetail {
		cols = append(cols, widget.TextColumn(i18n.Text("analytics.col_detail"), layout.Fit().Shrink(), func(r accountRow) string { return r.detail }))
	}
	server := widget.TextColumn(i18n.Text("analytics.col_server"), layout.Fit().Shrink(), func(r accountRow) string {
		return serverName(r.health.Server, r.health.Version)
	})
	server.Cell = func(st *theme.Styles, r accountRow) string {
		name := serverName(r.health.Server, r.health.Version)
		switch {
		case r.health.Unusual:
			return st.Warning.Render(name)
		case r.health.Server == "":
			return st.Muted.Render(name)
		}
		return name
	}
	contact := widget.TextColumn(i18n.Text("analytics.col_last_contact"), layout.Fit().Shrink(), func(r accountRow) string {
		return when(r.health.LastContact)
	})
	contact.Compare = widget.CompareBy(func(r accountRow) int64 { return r.health.LastContact.Unix() })
	failures := widget.CountColumn(i18n.Text("analytics.col_failures"), func(r accountRow) int { return r.health.Failures })
	failures.Cell = func(st *theme.Styles, r accountRow) string {
		n := fmt.Sprint(r.health.Failures)
		if r.health.Failures >= client.FailingAfter {
			return st.Error.Render(n)
		}
		return n
	}
	return append(cols,
		server,
		widget.TextColumn(i18n.Text("analytics.col_key_type"), layout.Fit().Shrink(), func(r accountRow) string {
			return orUnknown(r.health.SystemKeyType)
		}),
		contact,
		failures,
	)
}

// openKeys pushes the keys pick selects.
func openKeys(c *kit.Ctx, cl client.Client, title string, pick func(client.PublicKey) bool) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	list := func(ctx context.Context) ([]client.PublicKey, error) {
		keys, err := cl.ListPublicKeys(ctx)
		if err != nil {
			return nil, err
		}
		var picked []client.PublicKey
		for _, k := range keys {
			if pick(k) {
				picked = append(picked, k)
			}
		}
		return picked, nil
	}
	expires := widget.TextColumn(i18n.Text("analytics.col_expires"), layout.Fit().Shrink(), func(k client.PublicKey) string {
		if k.ExpiresAt.IsZero() {
			return i18n.T("analytics.never")
		}
		return widget.FormatTime(k.ExpiresAt)
	})
	expires.Compare = widget.CompareBy(func(k client.PublicKey) int64 { return k.ExpiresAt.Unix() })
	algorithm := widget.TextColumn(i18n.Text("analytics.col_algorithm"), layout.Fit().Shrink(), func(k client.PublicKey) string { return k.Algorithm })
	algorithm.Cell = func(st *theme.Styles, k client.PublicKey) string {
		if client.WeakKey(k) {
			return st.Warning.Render(k.Algorithm)
		}
		return k.Algorithm
	}
	router.Push(crud.New(i18n.Text("public_key.entity_singular"), i18n.Text("analytics.keys_title", title),
		func(k client.PublicKey) client.PublicKeyId { return k.Id }, list).
		Columns(
			widget.TextColumn(i18n.Text("analytics.col_comment"), layout.Fit().Shrink(), func(k client.PublicKey) string { return k.Comment }),
			widget.TextColumn(i18n.Text("analytics.col_description"), widget.AutoWidth(), func(k client.PublicKey) string { return k.Description }),
			algorithm,
			expires,
		).
		Search())
	return nil
}

// serverName is "OpenSSH 10.0p2", or "unknown".
func serverName(name, version string) string {
	if name == "" {
		return i18n.T("analytics.unknown")
	}
	return strings.TrimSpace(name + " " + version)
}

func orUnknown(s string) string {
	if s == "" {
		return i18n.T("analytics.unknown")
	}
	return s
}

// when is a time for a table, "never" for the zero time.
func when(t time.Time) string {
	if t.IsZero() {
		return i18n.T("analytics.never")
	}
	return widget.FormatTime(t)
}
