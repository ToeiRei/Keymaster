// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package dashboard is the start page: what needs attention, the deployment
// state, the inventory, the SSH servers and recent activity.
package dashboard

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// ReloadID is the ID of the reload button.
const ReloadID = "dashboard_reload"

// maxReleases is how many server releases the servers card lists.
const maxReleases = 5

// Page is the dashboard.
type Page struct {
	cl       client.Client
	activity func() client.AuditFilter
	data     *stats.Overview
	err      error
	loading  bool
	gen      int
	logs     *table.Table[client.AuditLog]
}

// *[Page] implements [kit.Refresher]
var _ kit.Refresher = (*Page)(nil)

// New shows the recent activity that activity selects.
func New(cl client.Client, activity func() client.AuditFilter) *Page {
	p := &Page{cl: cl, activity: activity}
	p.logs = table.New("dashboard_activity", func(l client.AuditLog) string { return strconv.FormatInt(int64(l.Id), 10) },
		table.Column[client.AuditLog]{ID: "time", Title: i18n.T("dashboard.log_col_time"), Width: 150,
			Text:    func(l client.AuditLog) string { return l.Timestamp.Local().Format("2006-01-02 15:04") },
			Compare: func(a, b client.AuditLog) int { return a.Timestamp.Compare(b.Timestamp) }},
		table.Column[client.AuditLog]{ID: "action", Title: i18n.T("dashboard.log_col_action"), Width: 200,
			Text: func(l client.AuditLog) string { return i18n.TAuditAction(l.Action) }},
		table.Column[client.AuditLog]{ID: "details", Title: i18n.T("dashboard.log_col_details"), Width: 560, Text: p.details},
	)
	return p
}

func (p *Page) details(l client.AuditLog) string {
	if p.data == nil {
		return ""
	}
	return p.data.Formatter.Details(l)
}

// Refresh loads the data again.
func (p *Page) Refresh(w *gg.Window) {
	p.gen++
	gen := p.gen
	p.loading = true
	filter := p.activity()
	kit.Load(w, func(ctx context.Context) (stats.Overview, error) { return stats.LoadOverview(ctx, p.cl, filter) },
		func(_ *gg.Window, d stats.Overview, err error) {
			if gen != p.gen {
				return
			}
			p.loading, p.err = false, err
			if err == nil {
				p.data = &d
				p.logs.SetItems(d.AuditLogs)
			}
		})
}

// Actions is the reload button beside the title.
func (p *Page) Actions(*gg.Window) []gg.View {
	return []gg.View{kit.Button(ReloadID, i18n.T("crud.reload"), p.Refresh, kit.Disabled(p.loading))}
}

// View is the cards over the recent activity.
func (p *Page) View(w *gg.Window) gg.View {
	if p.data == nil && p.err == nil && !p.loading {
		p.Refresh(w)
	}
	t := gg.CurrentTheme()
	var content []gg.View
	switch {
	case p.err != nil:
		content = append(content, kit.Styled(i18n.T("dashboard.error_title"), t.TextStyleError), kit.Muted(p.err.Error()))
	case p.data == nil:
		content = append(content, kit.Muted(i18n.T("crud.loading", i18n.T("menu.dashboard"))))
	}
	if d := p.data; d != nil {
		content = append(content,
			kit.Cards(
				kit.Card(i18n.T("dashboard.tile_attention"), attention(d)...),
				kit.Card(i18n.T("dashboard.tile_deployment"), deployment(d)...),
				kit.Card(i18n.T("dashboard.tile_inventory"), inventory(d)...),
				kit.Card(i18n.T("dashboard.tile_servers"), servers(d)...),
			),
			kit.Title(i18n.T("dashboard.recent_activity")),
		)
		if len(d.AuditLogs) == 0 {
			content = append(content, kit.Muted(i18n.T("dashboard.no_recent_activity")))
		} else {
			content = append(content, p.logs.View(w))
		}
	}
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: content})
}

func attention(d *stats.Overview) []gg.View {
	t := gg.CurrentTheme()
	if len(d.Findings) == 0 {
		return []gg.View{kit.Styled(i18n.T("dashboard.all_good"), t.TextStyleSuccess)}
	}
	var out []gg.View
	for _, f := range d.Findings {
		style := t.TextStyleWarning
		if stats.Serious(f.Code) {
			style = t.TextStyleError
		}
		out = append(out, kit.Styled(fmt.Sprintf("%d  %s", f.N, stats.FindingName(f.Code)), style))
	}
	return out
}

func deployment(d *stats.Overview) []gg.View {
	t := gg.CurrentTheme()
	state := kit.Styled(i18n.T("dashboard.all_deployed"), t.TextStyleSuccess)
	if d.Outdated > 0 {
		state = kit.Styled(i18n.T("dashboard.need_deploy", d.Outdated), t.TextStyleWarning)
	}
	share := float32(1)
	if d.Accounts > 0 {
		share = float32(d.UpToDate) / float32(d.Accounts)
	}
	return []gg.View{
		gg.ProgressBar(gg.ProgressBarCfg{ID: "dashboard_deployed", Percent: share, Sizing: gg.FillFixed, Height: 8,
			A11YCfg: gg.A11YCfg{A11YLabel: i18n.T("dashboard.tile_deployment")}}),
		kit.Wrapped(i18n.T("dashboard.up_to_date", d.UpToDate, d.Accounts)),
		state,
	}
}

func inventory(d *stats.Overview) []gg.View {
	t := gg.CurrentTheme()
	out := []gg.View{
		kit.Wrapped(i18n.T("dashboard.accounts_line", strconv.Itoa(d.Accounts), d.ActiveAccounts)),
		kit.Wrapped(i18n.T("dashboard.keys_line", strconv.Itoa(d.PublicKeys), d.AllAccountsKeys)),
	}
	if d.ExpiredKeys+d.ExpiringKeys > 0 {
		out = append(out, kit.Styled(i18n.T("dashboard.expiring_line", d.ExpiringKeys, d.ExpiredKeys), t.TextStyleWarning))
	}
	if d.WeakKeys > 0 {
		out = append(out, kit.Styled(i18n.T("dashboard.weak_line", d.WeakKeys), t.TextStyleWarning))
	}
	return out
}

func servers(d *stats.Overview) []gg.View {
	t := gg.CurrentTheme()
	if len(d.Releases) == 0 && d.UnknownServers == 0 {
		return []gg.View{kit.Muted(i18n.T("dashboard.no_servers"))}
	}
	var out []gg.View
	for _, r := range d.Releases[:min(maxReleases, len(d.Releases))] {
		line := fmt.Sprintf("%s: %d", strings.TrimSpace(r.Name+" "+r.Version), r.Accounts)
		if r.Unusual {
			out = append(out, kit.Styled(line, t.TextStyleWarning))
		} else {
			out = append(out, kit.Wrapped(line))
		}
	}
	if d.UnknownServers > 0 {
		out = append(out, kit.Muted(i18n.T("dashboard.servers_unknown", d.UnknownServers)))
	}
	return out
}
