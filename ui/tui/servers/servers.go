// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package servers is the overview of the server software the accounts' hosts
// ran at the last login.
package servers

import (
	"context"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
)

// record is one release with the accounts that run it, as user@host.
type record struct {
	server   client.Server
	accounts []string
}

func (r record) id() string { return r.server.Name + "\x00" + r.server.Version }

// name is the software, or "unknown" for the accounts whose server is not
// known.
func (r record) name() string {
	if r.server.Name == "" {
		return i18n.T("servers.unknown")
	}
	return r.server.Name
}

// New lists the server releases, most accounts first, grouped by software if
// the user chooses so.
func New(cl client.Client) *crud.List[record, string] {
	list := func(ctx context.Context) ([]record, error) {
		servers, err := cl.ListServers(ctx)
		if err != nil {
			return nil, err
		}
		accounts, err := cl.ListAccounts(ctx)
		if err != nil {
			return nil, err
		}
		names := make(map[client.AccountId]string, len(accounts))
		for _, a := range accounts {
			names[a.Id] = a.Username + "@" + a.Host
		}
		records := make([]record, len(servers))
		for i, s := range servers {
			records[i] = record{s, make([]string, len(s.Accounts))}
			for j, id := range s.Accounts {
				records[i].accounts[j] = names[id]
			}
		}
		return records, nil
	}
	return crud.New(i18n.Text("servers.entity_singular"), i18n.Text("servers.entity_plural"), record.id, list).
		Columns(columns()...).
		Search().
		Groupings(crud.GroupBy(i18n.Text("servers.group_software"), func(r record) []widget.GroupKey {
			return []widget.GroupKey{{Key: r.server.Name, Title: i18n.RawText(r.name())}}
		}))
}

func columns() []widget.Column[record] {
	name := widget.TextColumn(i18n.Text("servers.col_server"), layout.Fit().Shrink(), record.name)
	// software the connector is not mainly built for stands out, as in the
	// account list
	name.Cell = func(st *theme.Styles, r record) string {
		if r.server.Unusual {
			return st.Warning.Render(r.name())
		}
		if r.server.Name == "" {
			return st.Muted.Render(r.name())
		}
		return r.name()
	}
	return []widget.Column[record]{
		name,
		widget.TextColumn(i18n.Text("servers.col_version"), layout.Fit().Shrink(), func(r record) string { return r.server.Version }),
		widget.CountColumn(i18n.Text("servers.col_accounts"), func(r record) int { return len(r.server.Accounts) }),
		widget.TextColumn(i18n.Text("servers.col_hosts"), widget.AutoWidth(), func(r record) string { return strings.Join(r.accounts, ", ") }),
	}
}
