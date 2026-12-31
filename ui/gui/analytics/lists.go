// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package analytics

import (
	"cmp"
	"context"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/deploy"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
	"github.com/toeirei/keymaster/v2/ui/gui/tags"
)

// IDs of the lists' own controls.
const (
	AccountsID = "analytics_accounts"
	KeysID     = "analytics_keys"
	DeployID   = "analytics_deploy"
	RotateID   = "analytics_rotate"
	InfoID     = "analytics_info"
)

// sublist is a list with a title and a way back to the analysis.
type sublist[R any] struct {
	title string
	list  *crud.List[R]
	back  func(*gg.Window)
}

// *[sublist] implements [kit.Refresher]
var _ kit.Refresher = (*sublist[client.PublicKey])(nil)

// View is the list; its title and way back are the page's header.
func (s *sublist[R]) View(w *gg.Window) gg.View { return s.list.View(w) }

func (s *sublist[R]) head() (string, func(*gg.Window)) { return s.title, s.back }

func (s *sublist[R]) Refresh(w *gg.Window) { s.list.Reload(w) }

// Command does what a shortcut asks of the list.
func (s *sublist[R]) Command(w *gg.Window, c kit.Command) bool { return s.list.Command(w, c) }

func accountKey(r stats.AccountRow) string { return strconv.FormatInt(int64(r.Account.Id), 10) }

// newAccounts lists the accounts of e; changed runs after a deploy or rotate.
func newAccounts(cl client.Client, e stats.Entry, back, changed func(*gg.Window)) *sublist[stats.AccountRow] {
	s := &sublist[stats.AccountRow]{title: i18n.T("analytics.accounts_title", e.Label), back: back}
	load := func(ctx context.Context) ([]stats.AccountRow, error) { return stats.Accounts(ctx, cl, e.Accounts) }
	done := func(w *gg.Window) { s.list.Reload(w); changed(w) }
	s.list = crud.New(AccountsID, i18n.T("account.entity_singular"), i18n.T("account.entity_plural"), accountKey, load, accountColumns(e.Detail)...).
		Action(crud.Action[stats.AccountRow]{ID: DeployID, Label: i18n.T("analytics.btn_deploy"), Many: true, Do: func(w *gg.Window, rs []stats.AccountRow) {
			deploy.Run(w, deploy.Deploy, cl, accounts(rs), done)
		}}).
		Action(crud.Action[stats.AccountRow]{ID: RotateID, Label: i18n.T("analytics.btn_rotate"), Many: true, Do: func(w *gg.Window, rs []stats.AccountRow) {
			deploy.Rotate(w, cl, accounts(rs), done)
		}}).
		Action(crud.Action[stats.AccountRow]{ID: InfoID, Label: i18n.T("gui.host_info"), Do: func(w *gg.Window, rs []stats.AccountRow) {
			showInfo(w, cl, rs[0].Account)
		}})
	s.list.Table().OnActivate(func(w *gg.Window, r stats.AccountRow) { showInfo(w, cl, r.Account) })
	return s
}

func accounts(rs []stats.AccountRow) []client.Account {
	as := make([]client.Account, len(rs))
	for i, r := range rs {
		as[i] = r.Account
	}
	return as
}

func accountColumns(withDetail bool) []table.Column[stats.AccountRow] {
	cols := []table.Column[stats.AccountRow]{
		{ID: "account", Title: i18n.T("analytics.col_account"), Width: 260, Fill: true, Text: func(r stats.AccountRow) string { return r.Account.Address() }},
	}
	if withDetail {
		cols = append(cols, table.Column[stats.AccountRow]{ID: "detail", Title: i18n.T("analytics.col_detail"), Width: 120,
			Text: func(r stats.AccountRow) string { return r.Detail }})
	}
	return append(cols,
		table.Column[stats.AccountRow]{ID: "server", Title: i18n.T("analytics.col_server"), Width: 160, Rank: 2,
			Text: func(r stats.AccountRow) string { return stats.ServerName(r.Health.Server, r.Health.Version) }},
		table.Column[stats.AccountRow]{ID: "key_type", Title: i18n.T("analytics.col_key_type"), Width: 120, Rank: 4,
			Text: func(r stats.AccountRow) string { return stats.OrUnknown(r.Health.SystemKeyType) }},
		table.Column[stats.AccountRow]{ID: "contact", Title: i18n.T("analytics.col_last_contact"), Width: 170, Rank: 1,
			Text:    func(r stats.AccountRow) string { return when(r.Health.LastContact) },
			Tip:     func(r stats.AccountRow) string { return tags.Moment(r.Health.LastContact) },
			Compare: func(a, b stats.AccountRow) int { return a.Health.LastContact.Compare(b.Health.LastContact) }},
		table.Column[stats.AccountRow]{ID: "failures", Title: i18n.T("analytics.col_failures"), Width: 120, Rank: 3,
			Text:    func(r stats.AccountRow) string { return strconv.Itoa(r.Health.Failures) },
			Compare: func(a, b stats.AccountRow) int { return cmp.Compare(a.Health.Failures, b.Health.Failures) }},
	)
}

// when is how long t is past, for a table, "never" for the zero time.
func when(t time.Time) string {
	if t.IsZero() {
		return i18n.T("analytics.never")
	}
	return tags.Ago(t, time.Now())
}

// showInfo shows what Keymaster knows about the account's host.
func showInfo(w *gg.Window, cl client.Client, a client.Account) {
	kit.Load(w, func(ctx context.Context) ([]client.HostInfo, error) { return cl.AccountHostInfo(ctx, a.Id) },
		func(w *gg.Window, info []client.HostInfo, err error) {
			text := ""
			switch {
			case err != nil:
				text = err.Error()
			case len(info) == 0:
				text = i18n.T("analytics.info_none")
			}
			facts := make([]stage.Fact, len(info))
			for i, h := range info {
				facts[i] = stage.Fact{Label: h.Label.String(), Said: stage.Said{Text: h.Value.String()}}
			}
			kit.Facts(w, i18n.T("gui.host_info"), a.Address(), text, facts...)
		})
}

// newKeys lists the keys of e.
func newKeys(cl client.Client, e stats.Entry, back func(*gg.Window)) *sublist[client.PublicKey] {
	s := &sublist[client.PublicKey]{title: i18n.T("analytics.keys_title", e.Label), back: back}
	load := func(ctx context.Context) ([]client.PublicKey, error) { return stats.Keys(ctx, cl, e.Keys) }
	s.list = crud.New(KeysID, i18n.T("public_key.entity_singular"), i18n.T("public_key.entity_plural"),
		func(k client.PublicKey) string { return strconv.FormatInt(int64(k.Id), 10) }, load,
		table.Column[client.PublicKey]{ID: "comment", Title: i18n.T("analytics.col_comment"), Width: 200, Text: func(k client.PublicKey) string { return k.Comment }},
		table.Column[client.PublicKey]{ID: "description", Title: i18n.T("analytics.col_description"), Width: 260, Text: func(k client.PublicKey) string { return k.Description }},
		table.Column[client.PublicKey]{ID: "algorithm", Title: i18n.T("analytics.col_algorithm"), Width: 160, Text: func(k client.PublicKey) string { return k.Algorithm }},
		table.Column[client.PublicKey]{ID: "expires", Title: i18n.T("gui.expires.title"), Width: 150,
			Text: func(k client.PublicKey) string { text, _, _ := tags.ExpiryText(k.ExpiresAt); return text },
			Look: func(k client.PublicKey) table.Look {
				_, tone, pill := tags.ExpiryText(k.ExpiresAt)
				return table.Look{Tone: tone, Pill: pill}
			}, Tip: func(k client.PublicKey) string { return tags.Moment(k.ExpiresAt) },
			Compare: func(a, b client.PublicKey) int { return a.ExpiresAt.Compare(b.ExpiresAt) }},
	)
	return s
}
