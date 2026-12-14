// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package dashboard shows system and deployment status. It takes no keys, so
// it is never focused; its owner reloads it with the [Reload] event.
package dashboard

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/auditdisplay"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

type Data struct {
	AccountCount       int
	ActiveAccountCount int
	PublicKeyCount     int
	AllAccountsKeys    int
	AlgoCounts         map[string]int
	HostsUpToDate      int
	HostsOutdated      int
	AuditLogs          []client.AuditLog
	Formatter          auditdisplay.Formatter
	// TopServers are the most common server software, at most topServers,
	// all releases counted together; UnknownServers counts the accounts
	// whose server is not known.
	TopServers     []ServerCount
	UnknownServers int
}

// ServerCount is how many accounts run some server software.
type ServerCount struct {
	Name     string
	Unusual  bool
	Accounts int
}

// topServers is how many server names the dashboard shows.
const topServers = 3

// countServers sums the releases of each software, most accounts first, and
// keeps the top n.
func countServers(servers []client.Server, n int) ([]ServerCount, int) {
	var counts []ServerCount
	unknown := 0
	for _, s := range servers {
		if s.Name == "" {
			unknown += len(s.Accounts)
			continue
		}
		i := slices.IndexFunc(counts, func(c ServerCount) bool { return c.Name == s.Name })
		if i < 0 {
			counts = append(counts, ServerCount{s.Name, s.Unusual, 0})
			i = len(counts) - 1
		}
		counts[i].Accounts += len(s.Accounts)
	}
	slices.SortStableFunc(counts, func(a, b ServerCount) int { return b.Accounts - a.Accounts })
	return counts[:min(n, len(counts))], unknown
}

// Reload asks every mounted dashboard to reload, e.g. after a deploy.
type Reload struct{}

type loaded struct {
	data Data
	err  error
}

type Dashboard struct {
	client   client.Client
	activity func() client.AuditFilter
	data     *Data
	err      error
	loading  bool
	spinner  *widget.Spinner
}

// [Dashboard] implements [kit.Component]
var _ kit.Component = (*Dashboard)(nil)

// [Dashboard] implements [kit.Container]
var _ kit.Container = (*Dashboard)(nil)

// [Dashboard] implements [kit.Handler]
var _ kit.Handler = (*Dashboard)(nil)

// [Dashboard] implements [kit.Mounter]
var _ kit.Mounter = (*Dashboard)(nil)

// [Dashboard] implements [kit.Titled]
var _ kit.Titled = (*Dashboard)(nil)

// New shows the recent activity that activity selects.
func New(c client.Client, activity func() client.AuditFilter) *Dashboard {
	return &Dashboard{client: c, activity: activity, spinner: widget.NewSpinner(spinner.Points)}
}

func (d *Dashboard) Title() string { return i18n.T("menu.dashboard") }

func (d *Dashboard) Mount(c *kit.Ctx) tea.Cmd { return d.reload(c) }

func (d *Dashboard) reload(c *kit.Ctx) tea.Cmd {
	if d.loading {
		return nil
	}
	d.loading = true
	return c.Go(func(ctx context.Context) tea.Msg {
		data, err := Load(ctx, d.client, d.activity())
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

func (d *Dashboard) Children() []kit.Component {
	if d.loading {
		return []kit.Component{d.spinner}
	}
	return nil
}

func (d *Dashboard) FocusedChild() kit.Component { return nil }

// Load gathers the dashboard data with the recent activity filter selects.
func Load(ctx context.Context, c client.Client, filter client.AuditFilter) (Data, error) {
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
	rules, err := c.ListRules(ctx, false)
	if err != nil {
		return Data{}, err
	}
	logs, err := client.ListFilteredAuditLogs(ctx, c, filter, 0, 25)
	if err != nil {
		return Data{}, err
	}
	servers, err := c.ListServers(ctx)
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
		Formatter:      auditdisplay.New(accounts, publicKeys),
	}
	d.TopServers, d.UnknownServers = countServers(servers, topServers)
	for _, a := range accounts {
		if a.IsActive {
			d.ActiveAccountCount++
		}
	}
	now := time.Now()
	for _, k := range publicKeys {
		if ruleset.AllAccounts(rules, k, now) {
			d.AllAccountsKeys++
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
		fmt.Sprintf(i18n.T("dashboard.public_keys"), data.PublicKeyCount, data.AllAccountsKeys))
	current, dirty := pair(st.Value, st.Warning, true,
		fmt.Sprintf(i18n.T("dashboard.hosts_current_key"), data.HostsUpToDate),
		fmt.Sprintf(i18n.T("dashboard.hosts_past_keys"), data.HostsOutdated))

	heading := func(id string) string { return st.SectionTitle.Render(i18n.T(id)) }
	status := heading("dashboard.system_status")
	if d.loading {
		status += " " + c.Render(d.spinner, 4, 1)
	}

	lines := []string{
		status, "", accounts, keysLine, "",
		heading("dashboard.deployment_status"), "", current, dirty, "",
		heading("dashboard.security_posture"), "",
		st.Muted.Render(fmt.Sprintf(i18n.T("dashboard.key_type_spread"), algoSpread(data.AlgoCounts, st.Warning))),
		st.Muted.Render(i18n.T("dashboard.top_servers", serverSpread(data.TopServers, data.UnknownServers, st))), "",
		heading("dashboard.recent_activity"), "",
	}
	if len(data.AuditLogs) == 0 {
		lines = append(lines, st.Muted.Italic(true).Render(i18n.T("dashboard.no_recent_activity")))
	} else {
		lines = append(lines, activity(c, data.AuditLogs, data.Formatter, w)...)
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func activity(c *kit.Ctx, logs []client.AuditLog, f auditdisplay.Formatter, w int) []string {
	st := c.Theme()
	rows := make([][3]string, 0, len(logs))
	for _, l := range slices.Backward(logs) {
		rows = append(rows, [3]string{
			l.Timestamp.Local().Format("Jan 02 15:04"),
			i18n.TAuditAction(l.Action),
			f.Details(l),
		})
	}
	header := [3]string{
		i18n.T("dashboard.log_col_time"), i18n.T("dashboard.log_col_action"), i18n.T("dashboard.log_col_details"),
	}
	var widths [3]int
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
	label, value, ok := strings.Cut(line, ":")
	if !ok {
		return line, ""
	}
	return label + ":", strings.TrimSpace(value)
}

// serverSpread lists the top servers, software the connector is not mainly
// built for highlighted, and how many accounts are not known yet.
func serverSpread(top []ServerCount, unknown int, st *theme.Styles) string {
	var parts []string
	for _, s := range top {
		style := st.Value
		if s.Unusual {
			style = st.Warning
		}
		parts = append(parts, style.Render(fmt.Sprintf("%s: %d", s.Name, s.Accounts)))
	}
	if unknown > 0 {
		parts = append(parts, i18n.T("dashboard.servers_unknown", unknown))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

func algoSpread(counts map[string]int, style lipgloss.Style) string {
	if len(counts) == 0 {
		return "-"
	}
	var parts []string
	for _, a := range slices.Sorted(maps.Keys(counts)) {
		parts = append(parts, style.Render(fmt.Sprintf("%s: %d", a, counts[a])))
	}
	return strings.Join(parts, ", ")
}
