// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package analytics

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
)

// row is one group of an overview page; open lists its accounts or keys.
type row struct {
	id      string
	name    string
	version string
	count   int
	// weak counts the weak keys of the group
	weak int
	// warn highlights the name; muted dims it (unknown)
	warn, muted bool
	open        func(c *kit.Ctx) tea.Cmd
}

func (r row) key() string { return r.id }

// overview is a list of groups that opens each.
func overview(singular, plural fmt.Stringer, list func(context.Context) ([]row, error), cols ...widget.Column[row]) *crud.List[row, string] {
	return crud.New(singular, plural, row.key, list).
		Columns(cols...).
		Search().
		Open(func(c *kit.Ctx, r row) tea.Cmd { return r.open(c) })
}

// nameColumn shows the group's name, highlighted or dimmed.
func nameColumn(title fmt.Stringer) widget.Column[row] {
	col := widget.TextColumn(title, layout.Fit().Shrink(), func(r row) string { return r.name })
	col.Cell = func(st *theme.Styles, r row) string {
		switch {
		case r.warn:
			return st.Warning.Render(r.name)
		case r.muted:
			return st.Muted.Render(r.name)
		}
		return r.name
	}
	return col
}

func countColumn(title fmt.Stringer) widget.Column[row] {
	return widget.CountColumn(title, func(r row) int { return r.count })
}

// Attention lists the findings, most serious first, with how many accounts
// have each.
func Attention(cl client.Client) *crud.List[row, string] {
	list := func(ctx context.Context) ([]row, error) {
		health, err := cl.ListAccountHealth(ctx)
		if err != nil {
			return nil, err
		}
		counts := map[string]int{}
		for _, h := range health {
			for _, f := range h.Findings {
				counts[f.Code]++
			}
		}
		var rows []row
		for i, code := range client.FindingCodes {
			if counts[code] == 0 {
				continue
			}
			name := FindingName(code)
			rows = append(rows, row{id: code, name: name, count: counts[code], warn: i < seriousFindings,
				open: func(c *kit.Ctx) tea.Cmd {
					return openAccounts(c, cl, name, func(h client.AccountHealth) (string, bool) {
						for _, f := range h.Findings {
							if f.Code == code {
								return f.Detail, true
							}
						}
						return "", false
					}, true)
				}})
		}
		return rows, nil
	}
	return overview(i18n.Text("analytics.attention.singular"), i18n.Text("analytics.attention.plural"), list,
		nameColumn(i18n.Text("analytics.col_finding")), countColumn(i18n.Text("analytics.col_accounts")))
}

// seriousFindings is how many of client.FindingCodes are highlighted.
const seriousFindings = 3

// FindingName is the finding's name for a user.
func FindingName(code string) string { return i18n.T("analytics.finding." + code) }

// Servers lists the SSH server releases with how many accounts run each.
func Servers(cl client.Client) *crud.List[row, string] {
	list := func(ctx context.Context) ([]row, error) {
		servers, err := cl.ListServers(ctx)
		if err != nil {
			return nil, err
		}
		rows := make([]row, len(servers))
		for i, s := range servers {
			name := s.Name
			if name == "" {
				name = i18n.T("analytics.unknown")
			}
			title := serverName(s.Name, s.Version)
			rows[i] = row{id: s.Name + "\x00" + s.Version, name: name, version: s.Version, count: len(s.Accounts), warn: s.Unusual, muted: s.Name == "",
				open: func(c *kit.Ctx) tea.Cmd {
					return openAccounts(c, cl, title, func(h client.AccountHealth) (string, bool) {
						return "", h.Server == s.Name && (s.Name == "" || h.Version == s.Version)
					}, false)
				}}
		}
		return rows, nil
	}
	return overview(i18n.Text("analytics.servers.singular"), i18n.Text("analytics.servers.plural"), list,
		nameColumn(i18n.Text("analytics.col_type")),
		widget.TextColumn(i18n.Text("analytics.col_version"), layout.Fit().Shrink(), func(r row) string { return r.version }),
		countColumn(i18n.Text("analytics.col_accounts")))
}

// SystemKeys lists the types of Keymaster's own keys with how many accounts
// use each.
func SystemKeys(cl client.Client) *crud.List[row, string] {
	list := func(ctx context.Context) ([]row, error) {
		health, err := cl.ListAccountHealth(ctx)
		if err != nil {
			return nil, err
		}
		counts := map[string]int{}
		for _, h := range health {
			counts[h.SystemKeyType]++
		}
		rows := make([]row, 0, len(counts))
		for keyType, n := range counts {
			name := orUnknown(keyType)
			rows = append(rows, row{id: keyType, name: name, count: n, muted: keyType == "",
				open: func(c *kit.Ctx) tea.Cmd {
					return openAccounts(c, cl, name, func(h client.AccountHealth) (string, bool) {
						return "", h.SystemKeyType == keyType
					}, false)
				}})
		}
		sortRows(rows)
		return rows, nil
	}
	return overview(i18n.Text("analytics.system_keys.singular"), i18n.Text("analytics.system_keys.plural"), list,
		nameColumn(i18n.Text("analytics.col_type")), countColumn(i18n.Text("analytics.col_accounts")))
}

// UserKeys lists the algorithms of the public keys, with how many keys and
// how many weak ones use each.
func UserKeys(cl client.Client) *crud.List[row, string] {
	list := func(ctx context.Context) ([]row, error) {
		keys, err := cl.ListPublicKeys(ctx)
		if err != nil {
			return nil, err
		}
		groups := map[string]*row{}
		for _, k := range keys {
			g, ok := groups[k.Algorithm]
			if !ok {
				algorithm := k.Algorithm
				g = &row{id: algorithm, name: algorithm, open: func(c *kit.Ctx) tea.Cmd {
					return openKeys(c, cl, algorithm, func(k client.PublicKey) bool { return k.Algorithm == algorithm })
				}}
				groups[algorithm] = g
			}
			g.count++
			if client.WeakKey(k) {
				g.weak++
				g.warn = true
			}
		}
		rows := make([]row, 0, len(groups))
		for _, g := range groups {
			rows = append(rows, *g)
		}
		sortRows(rows)
		return rows, nil
	}
	weak := widget.CountColumn(i18n.Text("analytics.col_weak"), func(r row) int { return r.weak })
	weak.Cell = func(st *theme.Styles, r row) string {
		if r.weak > 0 {
			return st.Warning.Render(fmt.Sprint(r.weak))
		}
		return st.Muted.Render("0")
	}
	return overview(i18n.Text("analytics.user_keys.singular"), i18n.Text("analytics.user_keys.plural"), list,
		nameColumn(i18n.Text("analytics.col_algorithm")), countColumn(i18n.Text("analytics.col_keys")), weak)
}

// expiries are the expiry groups in the order shown, with their names.
var expiries = []struct {
	expiry client.Expiry
	name   string
}{
	{client.ExpiryPast, "analytics.expiry.past"},
	{client.ExpirySoon, "analytics.expiry.soon"},
	{client.ExpiryLater, "analytics.expiry.later"},
	{client.ExpiryNever, "analytics.expiry.never"},
}

// Expiry lists how many keys expired, expire soon, later or never.
func Expiry(cl client.Client) *crud.List[row, string] {
	list := func(ctx context.Context) ([]row, error) {
		keys, err := cl.ListPublicKeys(ctx)
		if err != nil {
			return nil, err
		}
		now := time.Now()
		var rows []row
		for _, e := range expiries {
			n := 0
			for _, k := range keys {
				if client.KeyExpiry(k, now) == e.expiry {
					n++
				}
			}
			if n == 0 {
				continue
			}
			name := i18n.T(e.name)
			rows = append(rows, row{id: e.name, name: name, count: n, warn: e.expiry <= client.ExpirySoon,
				open: func(c *kit.Ctx) tea.Cmd {
					return openKeys(c, cl, name, func(k client.PublicKey) bool { return client.KeyExpiry(k, time.Now()) == e.expiry })
				}})
		}
		return rows, nil
	}
	return overview(i18n.Text("analytics.expiry.singular"), i18n.Text("analytics.expiry.plural"), list,
		nameColumn(i18n.Text("analytics.col_expiry")), countColumn(i18n.Text("analytics.col_keys")))
}

// sortRows puts the largest groups first, unknown last.
func sortRows(rows []row) {
	slices.SortFunc(rows, func(a, b row) int {
		if a.muted != b.muted {
			if a.muted {
				return 1
			}
			return -1
		}
		if a.count != b.count {
			return b.count - a.count
		}
		return widget.CompareText(func(r row) string { return r.name })(a, b)
	})
}
