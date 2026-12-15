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
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/auditdisplay"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// tile is one box of the dashboard. lines gives its content for an inner
// width, the short form when compact.
type tile struct {
	title string
	lines func(w int, compact bool) []string
}

const (
	// minActivity is the fewest log rows worth showing.
	minActivity = 3
	// maxReleases is how many server releases a full tile lists.
	maxReleases = 5
	// barWidth caps the bars in the server tile.
	barWidth = 12
	sep      = " · "
)

// columnsFor is how many tiles fit side by side; four tiles split evenly.
func columnsFor(w int) int {
	switch {
	case w >= 160:
		return 4
	case w >= 90:
		return 2
	}
	return 1
}

// render lays out the tiles, most important first, framed if they fit and
// compact otherwise; tiles at the end are dropped until the rest fits. Recent
// activity gets the rows left. spin marks a reload in progress.
func render(st *theme.Styles, d *Data, spin string, w, h int) string {
	tiles := tilesFor(st, d)
	cols := columnsFor(w)
	for k := len(tiles); k >= 1; k-- {
		for _, framed := range []bool{true, false} {
			block := arrange(st, tiles[:k], w, min(cols, k), framed)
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

// arrange renders tiles in rows of cols, a shorter last row stretched;
// compact tiles have no frame and a blank line between rows.
func arrange(st *theme.Styles, tiles []tile, w, cols int, framed bool) []string {
	const gap = 1
	var out []string
	for i := 0; i < len(tiles); i += cols {
		row := tiles[i:min(i+cols, len(tiles))]
		tw := (w - gap*(len(row)-1)) / len(row)
		inner := tw
		if framed {
			inner = tw - 4
		}
		if inner < 1 {
			return nil
		}
		contents := make([][]string, len(row))
		height := 0
		for j, t := range row {
			contents[j] = t.lines(inner, !framed)
			height = max(height, len(contents[j]))
		}
		boxes := make([]string, len(row))
		for j, t := range row {
			lines := contents[j]
			for len(lines) < height {
				lines = append(lines, "")
			}
			if framed {
				boxes[j] = frame(st, t.title, lines, tw)
			} else {
				boxes[j] = block(st.SectionTitle.Render(t.title), lines, tw)
			}
		}
		if !framed && i > 0 {
			out = append(out, "")
		}
		joined := boxes[0]
		for _, b := range boxes[1:] {
			joined = lipgloss.JoinHorizontal(lipgloss.Top, joined, strings.Repeat(" ", gap), b)
		}
		out = append(out, strings.Split(joined, "\n")...)
	}
	return out
}

// fit cuts or pads line to exactly w cells.
func fit(line string, w int) string {
	line = ansi.Truncate(line, w, "…")
	return line + strings.Repeat(" ", max(0, w-lipgloss.Width(line)))
}

// frame draws lines in a box of width w with the title in its top border.
func frame(st *theme.Styles, title string, lines []string, w int) string {
	border := lipgloss.NewStyle().Foreground(st.Palette.Border)
	label := ansi.Truncate(title, max(0, w-6), "…")
	top := border.Render("┌─ ") + st.SectionTitle.Render(label) + border.Render(" "+strings.Repeat("─", max(0, w-5-lipgloss.Width(label)))+"┐")
	out := []string{top}
	for _, l := range lines {
		out = append(out, border.Render("│")+" "+fit(l, w-4)+" "+border.Render("│"))
	}
	out = append(out, border.Render("└"+strings.Repeat("─", max(0, w-2))+"┘"))
	return strings.Join(out, "\n")
}

// block is a compact tile: its title line, then lines, w wide.
func block(title string, lines []string, w int) string {
	out := []string{fit(title, w)}
	for _, l := range lines {
		out = append(out, fit(l, w))
	}
	return strings.Join(out, "\n")
}

// pack joins parts with sep into as few lines of width w as it can.
func pack(parts []string, w int) []string {
	var lines []string
	line := ""
	for _, p := range parts {
		switch {
		case line == "":
			line = p
		case lipgloss.Width(line)+lipgloss.Width(sep)+lipgloss.Width(p) <= w:
			line += sep + p
		default:
			lines = append(lines, line)
			line = p
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// bar draws n of total as width cells.
func bar(st *theme.Styles, n, total, width int) string {
	if width <= 0 {
		return ""
	}
	filled := 0
	if total > 0 {
		filled = (n*width + total/2) / total
		if n > 0 && filled == 0 {
			filled = 1
		}
	}
	return st.Value.Render(strings.Repeat("█", filled)) + st.Dim.Render(strings.Repeat("░", width-filled))
}

func tilesFor(st *theme.Styles, d *Data) []tile {
	return []tile{
		{i18n.T("dashboard.tile_attention"), func(w int, compact bool) []string { return attentionLines(st, d, w, compact) }},
		{i18n.T("dashboard.tile_deployment"), func(w int, compact bool) []string { return deploymentLines(st, d, w, compact) }},
		{i18n.T("dashboard.tile_inventory"), func(w int, compact bool) []string { return inventoryLines(st, d, w, compact) }},
		{i18n.T("dashboard.tile_servers"), func(w int, compact bool) []string { return serverLines(st, d, w, compact) }},
	}
}

func attentionLines(st *theme.Styles, d *Data, w int, compact bool) []string {
	if len(d.Findings) == 0 {
		return []string{st.Success.Render(i18n.T("dashboard.all_good"))}
	}
	style := func(code string) lipgloss.Style {
		for _, serious := range client.FindingCodes[:client.SeriousFindings] {
			if code == serious {
				return st.Error
			}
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
		return pack(parts, w)
	}
	return parts
}

func deploymentLines(st *theme.Styles, d *Data, w int, compact bool) []string {
	count := i18n.T("dashboard.up_to_date", d.UpToDate, d.Accounts)
	state := st.Success.Render(i18n.T("dashboard.all_deployed"))
	if d.Outdated > 0 {
		state = st.Warning.Render(i18n.T("dashboard.need_deploy", d.Outdated))
	}
	if compact {
		return pack([]string{count, state}, w)
	}
	return []string{bar(st, d.UpToDate, d.Accounts, min(barWidth*2, w-lipgloss.Width(count)-1)) + " " + count, state}
}

func inventoryLines(st *theme.Styles, d *Data, w int, compact bool) []string {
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
		return pack(lines, w)
	}
	return lines
}

func serverLines(st *theme.Styles, d *Data, w int, compact bool) []string {
	if len(d.Releases) == 0 && d.UnknownServers == 0 {
		return []string{st.Muted.Render(i18n.T("dashboard.no_servers"))}
	}
	name := func(r Release) string {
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
		return pack(parts, w)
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
		lines = append(lines, fit(name(r), labelW)+" "+bar(st, r.Accounts, most, barW)+" "+fmt.Sprintf("%*d", countW, r.Accounts))
	}
	if unknown != "" {
		lines = append(lines, unknown)
	}
	return lines
}

// activity is the log table, header and the newest rows that fit in rows.
func activity(st *theme.Styles, d *Data, w, rows int) []string {
	logs := recent(d.AuditLogs, rows-1)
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
			parts[i] = fit(r[i], widths[i])
		}
		return style.Render(ansi.Truncate(strings.Join(parts, "  "), w, "…"))
	}
	out := []string{line(header, st.Bold)}
	for _, r := range cells {
		out = append(out, line(r, st.Text))
	}
	return out
}
