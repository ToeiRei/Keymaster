// Copyright (c) 2025 ToeiRei
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
	"github.com/toeirei/keymaster/internal/i18n"
	"github.com/toeirei/keymaster/internal/tui/frame"
)

// renderDashboard renders the new, clean dashboard using the architectural
// contract from the debug test screen: header, nav, separator, body, footer.
// It intentionally avoids reusing the old view layout logic and focuses only
// on assembling informative widgets from `dashboardData`.
func renderDashboard(data dashboardData, width, height int, menuChoices []string, menuCursor int) string {
	if width < 10 || height < 5 {
		return "Terminal too small"
	}

	// Layout measurements inspired by debug.go contract
	navWidth := 24
	if width < 60 {
		navWidth = width / 3
	}
	sepWidth := 3
	bodyWidth := width - navWidth - sepWidth

	// Heights (reserve header + footer + separators similar to debug.go)
	headerHeight := 2
	footerHeight := 1
	separatorLines := 2
	// mainHeight is the available height for the main panes.
	mainHeight := height - headerHeight - footerHeight - separatorLines
	if mainHeight < 3 {
		mainHeight = 3
	}

	header := renderDashboardHeader(width)
	// horizontal separator like the PoC
	hSep := renderHorizontalSeparator(width)

	// Nav pane (build header into the viewport content to avoid Pane's
	// automatic separator line and match the PoC spacing)
	navPane := frame.NewPane()
	navVP := viewport.New(10, 3)
	// Build simple menu list content with header and spacing like PoC
	headerText := "🗂️  " + i18n.T("menu.navigation")
	var menuLines []string
	for i, c := range menuChoices {
		if i == menuCursor {
			menuLines = append(menuLines, fmt.Sprintf("▸ %s", c))
		} else {
			menuLines = append(menuLines, "  "+c)
		}
	}
	navContent := strings.Join(append([]string{"", headerText, ""}, menuLines...), "\n")
	navVP.SetContent(navContent)
	navPane.SetViewport(&navVP)
	navPane.SetBodyMargin(1)
	navPane.SetSize(navWidth, mainHeight)

	// Separator
	sep := renderSeparator(mainHeight)

	// Body pane (status + recent activity). Put the header into the
	// viewport content to avoid Pane's extra separator line.
	bodyPane := frame.NewPane()

	// Build body content in plain text sections: System status, Deployment
	// status, Security posture, Recent activity.
	var bLines []string

	// System Status (i18n)
	bLines = append(bLines, "📊 "+i18n.T("dashboard.system_status"))
	bLines = append(bLines, "")
	bLines = append(bLines, "  "+i18n.T("dashboard.accounts", data.accountCount, data.activeAccountCount))
	bLines = append(bLines, "  "+i18n.T("dashboard.public_keys", data.publicKeyCount, data.globalKeyCount))
	if data.systemKeySerial > 0 {
		bLines = append(bLines, "  "+i18n.T("dashboard.system_key", i18n.T("dashboard.system_key.active", data.systemKeySerial)))
	} else {
		bLines = append(bLines, "  "+i18n.T("dashboard.system_key", i18n.T("dashboard.system_key.not_generated")))
	}

	// Deployment Status (i18n)
	bLines = append(bLines, "", "🚚 "+i18n.T("dashboard.deployment_status"))
	bLines = append(bLines, "")
	bLines = append(bLines, "  "+i18n.T("dashboard.hosts_current_key", data.hostsUpToDate))
	bLines = append(bLines, "  "+i18n.T("dashboard.hosts_past_keys", data.hostsOutdated))

	// Security Posture (i18n)
	bLines = append(bLines, "", "🔐 "+i18n.T("dashboard.security_posture"))
	bLines = append(bLines, "")
	if data.keyAlgoBreakdown != "" {
		bLines = append(bLines, "  "+i18n.T("dashboard.key_type_spread", data.keyAlgoBreakdown))
	} else {
		bLines = append(bLines, "  "+i18n.T("dashboard.key_type_spread", ""))
	}

	// Recent Activity (i18n)
	bLines = append(bLines, "", "📝 "+i18n.T("dashboard.recent_activity"))
	bLines = append(bLines, "")
	if len(data.recentLogs) == 0 {
		bLines = append(bLines, "  "+i18n.T("dashboard.no_recent_activity"))
	} else {
		for _, log := range data.recentLogs {
			ts := ""
			if len(log.Timestamp) >= 16 {
				ts = log.Timestamp[5:16]
			} else {
				ts = time.Now().Format("01-02 15:04")
			}
			// Plain text: timestamp, action, details
			line := fmt.Sprintf("  %s %s - %s", ts, log.Action, log.Details)
			bLines = append(bLines, line)
		}
	}

	// Prepend a header row and spacing to match the PoC
	bodyHeader := "📋 " + i18n.T("menu.dashboard")
	bodyVP := viewport.New(10, 4)
	bodyVP.SetContent(strings.Join(append([]string{"", bodyHeader, ""}, bLines...), "\n"))
	bodyPane.SetViewport(&bodyVP)
	bodyPane.SetBodyMargin(1)
	bodyPane.SetSize(bodyWidth, mainHeight)

	// Compose main area
	left := navPane.View()
	right := bodyPane.View()
	mainArea := lipgloss.JoinHorizontal(lipgloss.Top, left, sep, right)

	footer := renderDashboardFooter(width)

	return lipgloss.JoinVertical(lipgloss.Left, header, hSep, mainArea, hSep, footer)
}

// renderDashboardHeader renders a compact header block (title + subtitle).
func renderDashboardHeader(width int) string {
	titleStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("60")).
		Bold(true).
		Width(width)

	subtitleStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("250")).
		Background(lipgloss.Color("60")).
		Width(width)

	// App name should remain on the top-left.
	title := titleStyle.Render(" 🔑 Keymaster")
	// Use translated subtitle if available, otherwise fallback to i18n key
	subtitle := subtitleStyle.Render(" " + i18n.T("dashboard.subtitle"))

	return lipgloss.JoinVertical(lipgloss.Left, title, subtitle)
}

// renderSeparator returns a vertical separator column matching the requested height.
func renderSeparator(height int) string {
	lines := make([]string, height)
	if height > 0 {
		lines[0] = ""
	}
	for i := 1; i < height-1; i++ {
		lines[i] = " │ "
	}
	if height > 1 {
		lines[height-1] = ""
	}
	return lipgloss.NewStyle().Width(3).Render(lipgloss.JoinVertical(lipgloss.Center, lines...))
}

// renderHorizontalSeparator produces a shortened horizontal line for box framing.
func renderHorizontalSeparator(width int) string {
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color("8"))

	sepWidth := width - 2
	if sepWidth < 0 {
		sepWidth = 0
	}
	line := " " + strings.Repeat("─", sepWidth) + " "
	return style.Render(line)
}

// renderDashboardFooter renders a simple footer/status bar.
func renderDashboardFooter(width int) string {
	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("255")).
		Background(lipgloss.Color("60")).
		Width(width)
	left := i18n.T("dashboard.footer")
	return footerStyle.Render(AlignFooter(left, "", width))
}
