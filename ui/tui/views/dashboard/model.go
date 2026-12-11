// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/auditdisplay"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/tablecontroll"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/util/slicest"
)

// copied from keymaster core for now
type Data = struct {
	AccountCount       int
	ActiveAccountCount int
	PublicKeyCount     int
	GlobalKeyCount     int
	AlgoCounts         map[string]int
	HostsUpToDate      int
	HostsOutdated      int
	SystemKeySerial    int
	AuditLogs          []AuditLogEntry
	AuditFormatter     auditdisplay.Formatter
}

type AuditLogEntry = client.AuditLog

type recentActivityRow struct {
	Timestamp string
	Action    string
	Details   string
}

type Model struct {
	data        Data
	err         error
	client      client.Client
	auditFilter *client.AuditFilter
	loadGen     int
	size        util.Size
}

func New(c client.Client, auditFilter *client.AuditFilter) *Model {
	return &Model{
		client:      c,
		auditFilter: auditFilter,
	}
}

func (m *Model) Init() tea.Cmd {
	// TODO setup table model and table controll
	return m.reload()
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if m.size.UpdateFromMsg(msg) {
		// TODO rerender table (only here)
		return nil
	}

	switch msg := msg.(type) {
	case deploy.MsgFinished:
		return m.reload()

	case MsgActivityFilterChanged:
		return m.reload()

	case msgReloadResult:
		if msg.gen != m.loadGen {
			return nil
		}
		m.data = msg.data
		m.err = msg.err
		// TODO rerender table (only here)
	}

	return nil
}

func (m Model) View() string {
	// TODO should not be needed! this being needed is a side effect of another problem.
	width := m.size.Width
	// if width <= 0 {
	// 	width = 80
	// }

	contentWidth := width
	// contentWidth := util.Clamp(36, width-4, 76)
	sectionTitleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	bodyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	valueStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	warnValueStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)

	if m.err != nil {
		errTitle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("1")).
			Bold(true).
			Render(i18n.T("dashboard.error_title"))
		errBody := lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Width(contentWidth).
			Render(m.err.Error())
		return lipgloss.JoinVertical(lipgloss.Left, errTitle, "", errBody)
	}

	// height := m.size.Height
	// if height <= 0 {
	// 	height = 24
	// }

	recentActivityRows := recentActivityTableRows(m.data.AuditLogs, m.data.AuditFormatter)
	accountsLine := fmt.Sprintf(i18n.T("dashboard.accounts"), m.data.ActiveAccountCount, m.data.AccountCount)
	publicKeysLine := fmt.Sprintf(i18n.T("dashboard.public_keys"), m.data.PublicKeyCount, m.data.GlobalKeyCount)
	currentLine := fmt.Sprintf(i18n.T("dashboard.hosts_current_key"), m.data.HostsUpToDate)
	dirtyLine := fmt.Sprintf(i18n.T("dashboard.hosts_past_keys"), m.data.HostsOutdated)
	accountsRendered, publicKeysRendered := renderAlignedPair(accountsLine, publicKeysLine, valueStyle, valueStyle, false)
	currentRendered, dirtyRendered := renderAlignedPair(currentLine, dirtyLine, valueStyle, warnValueStyle, true)

	lines := []string{
		sectionTitleStyle.Render(i18n.T("dashboard.system_status")),
		"",
		accountsRendered,
		publicKeysRendered,
		"",
		sectionTitleStyle.Render(i18n.T("dashboard.deployment_status")),
		"",
		currentRendered,
		dirtyRendered,
		"",
		sectionTitleStyle.Render(i18n.T("dashboard.security_posture")),
		"",
		bodyStyle.Render(fmt.Sprintf(i18n.T("dashboard.key_type_spread"), formatAlgoSpread(m.data.AlgoCounts, warnValueStyle))),
		"",
		sectionTitleStyle.Render(i18n.T("dashboard.recent_activity")),
		"",
	}

	if len(recentActivityRows) == 0 {
		lines = append(lines, bodyStyle.Italic(true).Render(i18n.T("dashboard.no_recent_activity")))
	} else {
		// maxLogRows := util.Clamp(3, height-14, 10)
		// if len(recentActivityRows) > maxLogRows {
		// 	recentActivityRows = recentActivityRows[:maxLogRows]
		// }

		recentActivityControll := tablecontroll.New(tablecontroll.Columns[recentActivityRow]{
			{Title: i18n.Text("dashboard.log_col_time"), View: func(row recentActivityRow) string { return row.Timestamp }, EvictionOrder: -1},
			{Title: i18n.Text("dashboard.log_col_action"), View: func(row recentActivityRow) string { return row.Action }, MaxWidth: 0.3, EvictionOrder: -1},
			{Title: i18n.Text("dashboard.log_col_details"), View: func(row recentActivityRow) string { return row.Details }, MaxWidth: 0.6},
		})

		// tableWidth := recentActivityControll.PreferredWidth(recentActivityRows, contentWidth)
		columns, rows := recentActivityControll.RenderBubblesTable(recentActivityRows, contentWidth)

		tableModel := table.New()
		tableModel.SetColumns(columns)
		tableModel.SetRows(nil) // unsets/hides cursor, because the authors could not code
		tableModel.SetRows(rows)
		tableModel.SetWidth(contentWidth)
		tableModel.SetHeight(len(rows) + 1)

		lines = append(lines, strings.Split(tableModel.View(), "\n")...)
	}

	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func formatAlgoSpread(algoCounts map[string]int, style lipgloss.Style) string {
	if len(algoCounts) == 0 {
		return "-"
	}

	algorithms := make([]string, 0, len(algoCounts))
	for algorithm := range algoCounts {
		algorithms = append(algorithms, algorithm)
	}
	slices.Sort(algorithms)

	parts := make([]string, 0, len(algorithms))
	for _, algorithm := range algorithms {
		parts = append(parts, style.Render(fmt.Sprintf("%s: %d", algorithm, algoCounts[algorithm])))
	}
	return strings.Join(parts, ", ")
}

func recentActivityTableRows(logs []AuditLogEntry, formatter auditdisplay.Formatter) []recentActivityRow {
	return slicest.Map(logs, func(al AuditLogEntry) recentActivityRow {
		return recentActivityRow{
			Timestamp: al.Timestamp.Format("Jan 02 15:04"),
			Action:    i18n.TAuditAction(al.Action),
			Details:   formatter.Details(al),
		}
	})
}

func renderAlignedPair(line1, line2 string, style1, style2 lipgloss.Style, alignValueRight bool) (string, string) {
	label1, value1 := splitLabelValue(line1)
	label2, value2 := splitLabelValue(line2)
	labelWidth := max(lipgloss.Width(label1), lipgloss.Width(label2))
	labelRenderer := lipgloss.NewStyle().Width(labelWidth)

	valueRenderer := lipgloss.NewStyle()
	if alignValueRight {
		valueWidth := max(lipgloss.Width(value1), lipgloss.Width(value2))
		valueRenderer = valueRenderer.Width(valueWidth).Align(lipgloss.Right)
	}

	render := func(label, value string, style lipgloss.Style) string {
		if value == "" {
			return style.Render(label)
		}
		return style.Render(labelRenderer.Render(label) + " " + valueRenderer.Render(value))
	}

	return render(label1, value1, style1), render(label2, value2, style2)
}

func splitLabelValue(line string) (string, string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) < 2 {
		return line, ""
	}
	return parts[0] + ":", strings.TrimSpace(parts[1])
}

func (m *Model) Focus(parentKeyMap help.KeyMap) tea.Cmd {
	return tea.Batch(
		m.reload(),
		util.AnnounceKeyMapCmd(parentKeyMap),
	)
}

func (m *Model) Blur() {}

// *[Model] implements [util.Model]
var _ util.Model = (*Model)(nil)

func (m *Model) reload() tea.Cmd {
	// TODO add empty skeleton loading state
	m.loadGen++
	gen := m.loadGen
	filter := *m.auditFilter
	return func() tea.Msg {
		ctx := context.Background()

		accounts, err := m.client.ListAccounts(ctx)
		if err != nil {
			return msgReloadResult{gen: gen, err: err}
		}

		publicKeys, err := m.client.ListPublicKeys(ctx)
		if err != nil {
			return msgReloadResult{gen: gen, err: err}
		}

		dirtyAccounts, err := m.client.ListAccountsDirty(ctx)
		if err != nil {
			return msgReloadResult{gen: gen, err: err}
		}

		auditLogs, err := client.ListFilteredAuditLogs(ctx, m.client, filter, 0, 25)
		if err != nil {
			return msgReloadResult{gen: gen, err: err}
		}

		return msgReloadResult{gen: gen, data: Data{
			AccountCount:       len(accounts),
			ActiveAccountCount: len(slicest.Filter(accounts, func(account client.Account) bool { return account.IsActive })),
			PublicKeyCount:     len(publicKeys),
			GlobalKeyCount:     len(slicest.Filter(publicKeys, func(publicKey client.PublicKey) bool { return publicKey.IsGlobal })),
			AlgoCounts: slicest.ToMap(
				slicest.Reduce(
					slicest.Map(
						publicKeys,
						func(publicKey client.PublicKey) string { return publicKey.Algorithm },
					),
					func(algo string, algos []string) []string {
						if !slices.Contains(algos, algo) {
							algos = append(algos, algo)
						}
						return algos
					},
				),
				func(algo string) (string, int) {
					return algo, len(slicest.Filter(publicKeys, func(publicKey client.PublicKey) bool { return publicKey.Algorithm == algo }))
				},
			),
			HostsUpToDate:   len(accounts) - len(dirtyAccounts),
			HostsOutdated:   len(dirtyAccounts),
			SystemKeySerial: 0,
			AuditLogs:       auditLogs,
			AuditFormatter:  auditdisplay.New(accounts, publicKeys),
		}}
	}
}
