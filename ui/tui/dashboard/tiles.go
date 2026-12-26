// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/tiles"
)

const (
	// minActivity is the fewest log rows worth showing.
	minActivity = 3
	// maxReleases is how many server releases a full tile lists.
	maxReleases = 5
	// barWidth caps the bars in the server tile.
	barWidth = 12
)

// render lays out the tiles, most important first, framed if they fit and
// compact otherwise; tiles at the end are dropped until the rest fits. Recent
// activity gets the rows left. spin marks a reload in progress.
func render(st *theme.Styles, d *stats.Overview, spin string, w, h int) string {
	ts := tilesFor(st, d)
	for k := len(ts); k >= 1; k-- {
		for _, framed := range []bool{true, false} {
			block, _ := tiles.Arrange(st, ts[:k], w, tiles.Columns(w, k), framed)
			if len(block) > h {
				continue
			}
			if spin != "" && len(block) > 0 {
				block[0] = ansi.Truncate(block[0], max(0, w-lipgloss.Width(spin)-1), "") + " " + spin
			}
			if rows := h - len(block) - 3; rows >= minActivity { // gap, title, header
				block = append(block, "", st.SectionTitle.Render(i18n.T("dashboard.recent_activity")))
				block = append(block, activity(st, d, w, rows)...)
			}
			return strings.Join(block, "\n")
		}
	}
	return ""
}

func tilesFor(st *theme.Styles, d *stats.Overview) []tiles.Tile {
	return []tiles.Tile{
		{i18n.T("dashboard.tile_attention"), func(w int, compact bool) []string { return attentionLines(st, d, w, compact) }},
		{i18n.T("dashboard.tile_deployment"), func(w int, compact bool) []string { return deploymentLines(st, d, w, compact) }},
		{i18n.T("dashboard.tile_inventory"), func(w int, compact bool) []string { return inventoryLines(st, d, w, compact) }},
		{i18n.T("dashboard.tile_servers"), func(w int, compact bool) []string { return serverLines(st, d, w, compact) }},
	}
}

func attentionLines(st *theme.Styles, d *stats.Overview, w int, compact bool) []string {
	if len(d.Findings) == 0 {
		return []string{st.Success.Render(i18n.T("dashboard.all_good"))}
	}
	style := func(code string) lipgloss.Style {
		if stats.Serious(code) {
			return st.Error
		}
		return st.Warning
	}
	var parts []string
	for _, f := range d.Findings {
		parts = append(parts, style(f.Code).Render(fmt.Sprintf("%3d", f.N))+"  "+i18n.T("analytics.finding."+f.Code))
	}
	if compact {
		for i, f := range d.Findings {
			parts[i] = style(f.Code).Render(fmt.Sprint(f.N)) + " " + i18n.T("analytics.finding."+f.Code)
		}
		return tiles.Pack(parts, w)
	}
	return parts
}

func deploymentLines(st *theme.Styles, d *stats.Overview, w int, compact bool) []string {
	count := i18n.T("dashboard.up_to_date", d.UpToDate, d.Accounts)
	state := st.Success.Render(i18n.T("dashboard.all_deployed"))
	if d.Outdated > 0 {
		state = st.Warning.Render(i18n.T("dashboard.need_deploy", d.Outdated))
	}
	if compact {
		return tiles.Pack([]string{count, state}, w)
	}
	return []string{tiles.Bar(st, d.UpToDate, d.Accounts, min(barWidth*2, w-lipgloss.Width(count)-1)) + " " + count, state}
}

func inventoryLines(st *theme.Styles, d *stats.Overview, w int, compact bool) []string {
	lines := []string{
		i18n.T("dashboard.accounts_line", st.Value.Render(fmt.Sprint(d.Accounts)), d.ActiveAccounts),
		i18n.T("dashboard.keys_line", st.Value.Render(fmt.Sprint(d.PublicKeys)), d.AllAccountsKeys),
	}
	if d.ExpiredKeys+d.ExpiringKeys > 0 {
		lines = append(lines, st.Warning.Render(i18n.T("dashboard.expiring_line", d.ExpiringKeys, d.ExpiredKeys)))
	}
	if d.WeakKeys > 0 {
		lines = append(lines, st.Warning.Render(i18n.T("dashboard.weak_line", d.WeakKeys)))
	}
	if compact {
		return tiles.Pack(lines, w)
	}
	return lines
}

func serverLines(st *theme.Styles, d *stats.Overview, w int, compact bool) []string {
	if len(d.Releases) == 0 && d.UnknownServers == 0 {
		return []string{st.Muted.Render(i18n.T("dashboard.no_servers"))}
	}
	name := func(r stats.Release) string {
		label := strings.TrimSpace(r.Name + " " + r.Version)
		if r.Unusual {
			return st.Warning.Render(label)
		}
		return label
	}
	unknown := ""
	if d.UnknownServers > 0 {
		unknown = st.Muted.Render(i18n.T("dashboard.servers_unknown", d.UnknownServers))
	}
	if compact {
		var parts []string
		for _, r := range d.Releases[:min(3, len(d.Releases))] {
			parts = append(parts, name(r)+": "+fmt.Sprint(r.Accounts))
		}
		if unknown != "" {
			parts = append(parts, unknown)
		}
		return tiles.Pack(parts, w)
	}
	shown := d.Releases[:min(maxReleases, len(d.Releases))]
	labelW, countW, most := 0, 0, 0
	for _, r := range shown {
		labelW = max(labelW, lipgloss.Width(name(r)))
		countW = max(countW, len(fmt.Sprint(r.Accounts)))
		most = max(most, r.Accounts)
	}
	labelW = min(labelW, max(1, w-countW-4))
	barW := min(barWidth, w-labelW-countW-2)
	var lines []string
	for _, r := range shown {
		lines = append(lines, tiles.Fit(name(r), labelW)+" "+tiles.Bar(st, r.Accounts, most, barW)+" "+fmt.Sprintf("%*d", countW, r.Accounts))
	}
	if unknown != "" {
		lines = append(lines, unknown)
	}
	return lines
}

// activity is the log table, header and the newest rows that fit in rows.
func activity(st *theme.Styles, d *stats.Overview, w, rows int) []string {
	logs := stats.Recent(d.AuditLogs, rows-1)
	if len(logs) == 0 {
		return []string{st.Muted.Italic(true).Render(i18n.T("dashboard.no_recent_activity"))}
	}
	return table(st, logs, d.Formatter, w)
}

func table(st *theme.Styles, logs []client.AuditLog, f auditdisplay.Formatter, w int) []string {
	cells := make([][3]string, 0, len(logs))
	for _, l := range logs {
		cells = append(cells, [3]string{
			l.Timestamp.Local().Format("Jan 02 15:04"),
			i18n.TAuditAction(l.Action),
			f.Details(l),
		})
	}
	header := [3]string{
		i18n.T("dashboard.log_col_time"), i18n.T("dashboard.log_col_action"), i18n.T("dashboard.log_col_details"),
	}
	var widths [3]int
	for _, r := range append([][3]string{header}, cells...) {
		for i := range 2 {
			widths[i] = max(widths[i], lipgloss.Width(r[i]))
		}
	}
	widths[2] = max(0, w-widths[0]-widths[1]-4)
	line := func(r [3]string, style lipgloss.Style) string {
		parts := make([]string, 3)
		for i := range 3 {
			parts[i] = tiles.Fit(r[i], widths[i])
		}
		return style.Render(ansi.Truncate(strings.Join(parts, "  "), w, "…"))
	}
	out := []string{line(header, st.Bold)}
	for _, r := range cells {
		out = append(out, line(r, st.Text))
	}
	return out
}
