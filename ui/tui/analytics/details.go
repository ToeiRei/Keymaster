// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package analytics is the statistics page: each tile groups accounts or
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
	"github.com/toeirei/keymaster/v2/client/stats"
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

// openAccounts pushes the accounts match picks, with deploy, rotate and host
// info; withDetail adds the detail column.
func openAccounts(c *kit.Ctx, cl client.Client, title string, m stats.Match, withDetail bool) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	list := func(ctx context.Context) ([]stats.AccountRow, error) { return stats.Accounts(ctx, cl, m) }
	l := crud.New(i18n.Text("account.entity_singular"), i18n.Text("analytics.accounts_title", title),
		func(r stats.AccountRow) client.AccountId { return r.Account.Id }, list).
		Columns(accountColumns(withDetail)...).
		Search().
		Multi().
		Open(func(c *kit.Ctx, r stats.AccountRow) tea.Cmd { return showInfo(c, cl, r.Account) }).
		Menu(
			crud.Many(i18n.Text("analytics.btn_deploy"), key.Binding{}, func(c *kit.Ctx, rs []stats.AccountRow) tea.Cmd {
				deploy.Run(c, deploy.Deploy, cl, rowAccounts(rs), func(id client.AccountId) bool { return dirtyIn(rs, id) }, func() tea.Cmd { return crud.Reload(c) })
				return nil
			}),
			crud.Many(i18n.Text("analytics.btn_rotate"), key.Binding{}, func(c *kit.Ctx, rs []stats.AccountRow) tea.Cmd {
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

func rowAccounts(rs []stats.AccountRow) []client.Account {
	as := make([]client.Account, len(rs))
	for i, r := range rs {
		as[i] = r.Account
	}
	return as
}

func dirtyIn(rs []stats.AccountRow, id client.AccountId) bool {
	for _, r := range rs {
		if r.Account.Id == id {
			return r.Dirty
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
		lines = append(lines, client.HostInfoLines(info)...)
		message.Open(c, message.Info, i18n.RawText(strings.Join(lines, "\n")), nil)
		return nil
	})
	return nil
}

func accountColumns(withDetail bool) []widget.Column[stats.AccountRow] {
	cols := []widget.Column[stats.AccountRow]{
		widget.TextColumn(i18n.Text("analytics.col_account"), layout.Fit().Shrink(), func(r stats.AccountRow) string {
			return r.Account.Address()
		}),
	}
	if withDetail {
		cols = append(cols, widget.TextColumn(i18n.Text("analytics.col_detail"), layout.Fit().Shrink(), func(r stats.AccountRow) string { return r.Detail }))
	}
	server := widget.TextColumn(i18n.Text("analytics.col_server"), layout.Fit().Shrink(), func(r stats.AccountRow) string {
		return stats.ServerName(r.Health.Server, r.Health.Version)
	})
	server.Cell = func(st *theme.Styles, r stats.AccountRow) string {
		name := stats.ServerName(r.Health.Server, r.Health.Version)
		switch {
		case r.Health.Unusual:
			return st.Warning.Render(name)
		case r.Health.Server == "":
			return st.Muted.Render(name)
		}
		return name
	}
	contact := widget.TextColumn(i18n.Text("analytics.col_last_contact"), layout.Fit().Shrink(), func(r stats.AccountRow) string {
		return when(r.Health.LastContact)
	})
	contact.Compare = widget.CompareBy(func(r stats.AccountRow) int64 { return r.Health.LastContact.Unix() })
	failures := widget.CountColumn(i18n.Text("analytics.col_failures"), func(r stats.AccountRow) int { return r.Health.Failures })
	failures.Cell = func(st *theme.Styles, r stats.AccountRow) string {
		n := fmt.Sprint(r.Health.Failures)
		if r.Health.Failures >= client.FailingAfter {
			return st.Error.Render(n)
		}
		return n
	}
	return append(cols,
		server,
		widget.TextColumn(i18n.Text("analytics.col_key_type"), layout.Fit().Shrink(), func(r stats.AccountRow) string {
			return stats.OrUnknown(r.Health.SystemKeyType)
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
	list := func(ctx context.Context) ([]client.PublicKey, error) { return stats.Keys(ctx, cl, pick) }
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

// when is a time for a table, "never" for the zero time.
func when(t time.Time) string {
	if t.IsZero() {
		return i18n.T("analytics.never")
	}
	return widget.FormatTime(t)
}
