// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package dashboard shows system and deployment status.
package dashboard

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/client"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

type Data struct {
	AccountCount       int
	ActiveAccountCount int
	PublicKeyCount     int
	GlobalKeyCount     int
	AlgoCounts         map[string]int
	HostsUpToDate      int
	HostsOutdated      int
	AuditLogs          []client.AuditLog
}

// Reload asks every mounted dashboard to reload, e.g. after a deploy.
type Reload struct{}

type loaded struct {
	data Data
	err  error
}

type Dashboard struct {
	client  client.Client
	data    *Data
	err     error
	loading bool
	spinner *widget.Spinner
}

// [Dashboard] implements [kit.Component]
var _ kit.Component = (*Dashboard)(nil)

// [Dashboard] implements [kit.Container]
var _ kit.Container = (*Dashboard)(nil)

// [Dashboard] implements [kit.Keyed]
var _ kit.Keyed = (*Dashboard)(nil)

// [Dashboard] implements [kit.Handler]
var _ kit.Handler = (*Dashboard)(nil)

// [Dashboard] implements [kit.Mounter]
var _ kit.Mounter = (*Dashboard)(nil)

// [Dashboard] implements [kit.Titled]
var _ kit.Titled = (*Dashboard)(nil)

func New(c client.Client) *Dashboard {
	return &Dashboard{client: c, spinner: widget.NewSpinner(spinner.Points)}
}

func (d *Dashboard) Title() string { return i18n.T("menu.dashboard") }

func (d *Dashboard) Mount(c *kit.Ctx) tea.Cmd { return d.reload(c) }

func (d *Dashboard) reload(c *kit.Ctx) tea.Cmd {
	if d.loading {
		return nil
	}
	d.loading = true
	cl := d.client
	return c.Go(func(ctx context.Context) tea.Msg {
		data, err := Load(ctx, cl)
		return loaded{data, err}
	})
}

func (d *Dashboard) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loaded:
		d.loading = false
		d.err = msg.err
		if msg.err == nil {
			d.data = &msg.data
		}
	case Reload:
		return d.reload(c)
	}
	return nil
}

func (d *Dashboard) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: keys.Reload(), Do: d.reload}}
}

func (d *Dashboard) Children() []kit.Component {
	if d.loading {
		return []kit.Component{d.spinner}
	}
	return nil
}

func (d *Dashboard) FocusedChild() kit.Component { return nil }

// Load gathers the dashboard data.
func Load(ctx context.Context, c client.Client) (Data, error) {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return Data{}, err
	}
	publicKeys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return Data{}, err
	}
	dirty, err := c.ListAccountsDirty(ctx)
	if err != nil {
		return Data{}, err
	}
	logs, err := c.ListAuditLogs(ctx, 0, 25)
	if err != nil {
		return Data{}, err
	}

	d := Data{
		AccountCount:   len(accounts),
		PublicKeyCount: len(publicKeys),
		AlgoCounts:     map[string]int{},
		HostsUpToDate:  len(accounts) - len(dirty),
		HostsOutdated:  len(dirty),
		AuditLogs:      logs,
	}
	for _, a := range accounts {
		if a.IsActive {
			d.ActiveAccountCount++
		}
	}
	for _, k := range publicKeys {
		if k.IsGlobal {
			d.GlobalKeyCount++
		}
		d.AlgoCounts[k.Algorithm]++
	}
	return d, nil
}

func (d *Dashboard) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	if d.err != nil {
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Error.Render(i18n.T("dashboard.error_title")),
			"",
			st.Muted.Width(w).Render(d.err.Error()),
		)
	}
	if d.data == nil {
		return c.Render(d.spinner, 4, 1) + " " + st.Muted.Render(i18n.T("crud.loading", i18n.T("menu.dashboard")))
	}
	data := d.data

	accounts, keysLine := pair(st.Value, st.Value, false,
		fmt.Sprintf(i18n.T("dashboard.accounts"), data.ActiveAccountCount, data.AccountCount),
		fmt.Sprintf(i18n.T("dashboard.public_keys"), data.PublicKeyCount, data.GlobalKeyCount))
	current, dirty := pair(st.Value, st.Warning, true,
		fmt.Sprintf(i18n.T("dashboard.hosts_current_key"), data.HostsUpToDate),
		fmt.Sprintf(i18n.T("dashboard.hosts_past_keys"), data.HostsOutdated))

	heading := func(s string) string {
		title := st.SectionTitle.Render(i18n.T(s))
		if s == "dashboard.system_status" && d.loading {
			title += " " + c.Render(d.spinner, 4, 1)
		}
		return title
	}

	lines := []string{
		heading("dashboard.system_status"), "", accounts, keysLine, "",
		heading("dashboard.deployment_status"), "", current, dirty, "",
		heading("dashboard.security_posture"), "",
		st.Muted.Render(fmt.Sprintf(i18n.T("dashboard.key_type_spread"), algoSpread(data.AlgoCounts, st.Warning))), "",
		heading("dashboard.recent_activity"), "",
	}
	if len(data.AuditLogs) == 0 {
		lines = append(lines, st.Muted.Italic(true).Render(i18n.T("dashboard.no_recent_activity")))
	} else {
		lines = append(lines, activity(c, data.AuditLogs, w)...)
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func activity(c *kit.Ctx, logs []client.AuditLog, w int) []string {
	st := c.Theme()
	rows := make([][3]string, 0, len(logs))
	for _, l := range slices.Backward(logs) {
		rows = append(rows, [3]string{
			l.Timestamp.Format("Jan 02 15:04"),
			actionTitle(strings.TrimSpace(l.Action)),
			strings.TrimSpace(strings.ReplaceAll(l.Details.String(), "\n", " ")),
		})
	}
	header := [3]string{i18n.T("dashboard.log_col_time"), i18n.T("dashboard.log_col_action"), i18n.T("dashboard.log_col_details")}
	widths := [3]int{}
	for _, r := range append([][3]string{header}, rows...) {
		for i := range 2 {
			widths[i] = max(widths[i], lipgloss.Width(r[i]))
		}
	}
	widths[2] = max(0, w-widths[0]-widths[1]-4)

	line := func(r [3]string, style lipgloss.Style) string {
		cells := make([]string, 3)
		for i := range 3 {
			cells[i] = lipgloss.NewStyle().Width(widths[i]).Render(ansi.Truncate(r[i], widths[i], "…"))
		}
		return style.Render(strings.Join(cells, "  "))
	}
	out := []string{line(header, st.Bold)}
	for _, r := range rows {
		out = append(out, line(r, st.Text))
	}
	return out
}

func pair(s1, s2 lipgloss.Style, rightAlign bool, line1, line2 string) (string, string) {
	l1, v1 := split(line1)
	l2, v2 := split(line2)
	labelW := max(lipgloss.Width(l1), lipgloss.Width(l2))
	value := lipgloss.NewStyle()
	if rightAlign {
		value = value.Width(max(lipgloss.Width(v1), lipgloss.Width(v2))).Align(lipgloss.Right)
	}
	render := func(l, v string, s lipgloss.Style) string {
		if v == "" {
			return s.Render(l)
		}
		return s.Render(lipgloss.NewStyle().Width(labelW).Render(l) + " " + value.Render(v))
	}
	return render(l1, v1, s1), render(l2, v2, s2)
}

func split(line string) (string, string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) < 2 {
		return line, ""
	}
	return parts[0] + ":", strings.TrimSpace(parts[1])
}

func algoSpread(counts map[string]int, style lipgloss.Style) string {
	if len(counts) == 0 {
		return "-"
	}
	algos := make([]string, 0, len(counts))
	for a := range counts {
		algos = append(algos, a)
	}
	sort.Strings(algos)
	parts := make([]string, len(algos))
	for i, a := range algos {
		parts[i] = style.Render(fmt.Sprintf("%s: %d", a, counts[a]))
	}
	return strings.Join(parts, ", ")
}

func actionTitle(action string) string {
	if action == "" {
		return i18n.T("dashboard.unknown_action")
	}
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(action, "_", " ")))
	for i, w := range words {
		r := []rune(w)
		words[i] = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return strings.Join(words, " ")
}
