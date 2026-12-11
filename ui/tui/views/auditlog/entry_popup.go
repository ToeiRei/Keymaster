// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/auditdisplay"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/popup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
)

type entryPopup struct {
	entry     client.AuditLog
	formatter auditdisplay.Formatter
	viewport  viewport.Model
	size      util.Size
	focused   bool
}

func newEntryPopup(entry client.AuditLog, formatter auditdisplay.Formatter) *entryPopup {
	return &entryPopup{entry: entry, formatter: formatter, viewport: viewport.New(1, 1)}
}

type entryKeyMap struct{}

func entryClose() key.Binding {
	return key.NewBinding(key.WithKeys("esc", "enter"), key.WithHelp("enter/esc", i18n.T("keys.close")))
}

func (entryKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{keys.LineUp(), keys.LineDown(), keys.PageUp(), keys.PageDown(), entryClose()}
}

func (k entryKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{k.ShortHelp(), {keys.GotoTop(), keys.GotoBottom()}}
}

func (m *entryPopup) Init() tea.Cmd { return nil }

func (m *entryPopup) Update(msg tea.Msg) tea.Cmd {
	if m.size.UpdateFromMsg(msg) {
		m.resize()
		return nil
	}
	if !m.focused {
		return nil
	}
	if msg, ok := msg.(tea.KeyMsg); ok {
		switch {
		case key.Matches(msg, entryClose()):
			return popup.Close()
		case key.Matches(msg, keys.LineUp()):
			m.viewport.ScrollUp(1)
		case key.Matches(msg, keys.LineDown()):
			m.viewport.ScrollDown(1)
		case key.Matches(msg, keys.PageUp()):
			m.viewport.PageUp()
		case key.Matches(msg, keys.PageDown()):
			m.viewport.PageDown()
		case key.Matches(msg, keys.GotoTop()):
			m.viewport.GotoTop()
		case key.Matches(msg, keys.GotoBottom()):
			m.viewport.GotoBottom()
		}
	}
	return nil
}

func (m *entryPopup) View() string {
	if m.size.Width <= 0 || m.size.Height <= 0 {
		return ""
	}
	if m.size.Height == 1 {
		return m.viewport.View()
	}
	title := ansi.Truncate(i18n.T("auditlog.entry_title"), m.viewport.Width, "")
	return lipgloss.JoinVertical(lipgloss.Left, title, m.viewport.View())
}

func (m *entryPopup) Focus(parent help.KeyMap) tea.Cmd {
	m.focused = true
	return util.AnnounceKeyMapCmd(parent, entryKeyMap{})
}

func (m *entryPopup) Blur() { m.focused = false }

func (m *entryPopup) resize() {
	m.viewport.Width = max(1, min(m.size.Width, 100))
	m.viewport.Height = max(1, m.size.Height-1)
	m.viewport.SetContent(ansi.Hardwrap(m.content(), m.viewport.Width, true))
	m.viewport.SetYOffset(m.viewport.YOffset)
}

// safeSummary keeps printable characters intact while escaping terminal controls.
func safeSummary(s string) string {
	var out strings.Builder
	for _, r := range s {
		if strconv.IsPrint(r) {
			out.WriteRune(r)
		} else {
			quoted := strconv.QuoteRune(r)
			out.WriteString(quoted[1 : len(quoted)-1])
		}
	}
	return out.String()
}

// content escapes control characters while retaining every original field.
func (m *entryPopup) content() string {
	e := m.entry
	lines := []string{
		fmt.Sprintf("%s: %d", i18n.T("auditlog.entry_id"), e.Id),
		fmt.Sprintf("%s: %s", i18n.T("auditlog.col_time"), e.Timestamp.Format(time.RFC3339Nano)),
		fmt.Sprintf("%s: %q", i18n.T("auditlog.col_action"), i18n.TAuditAction(e.Action)),
		fmt.Sprintf("%s: %q", i18n.T("auditlog.entry_action_code"), e.Action),
		fmt.Sprintf("%s: %q", i18n.T("auditlog.col_user"), e.Metadata.Hostuser),
		fmt.Sprintf("%s: %q", i18n.T("auditlog.entry_host"), e.Metadata.Hostname),
		fmt.Sprintf("%s: %q", i18n.T("auditlog.entry_referrer"), e.Metadata.Referer),
		"",
		fmt.Sprintf("%s: %s", i18n.T("auditlog.entry_summary"), safeSummary(m.formatter.Details(e))),
		"",
		i18n.T("auditlog.entry_fields") + ":",
	}
	for _, detail := range e.Details {
		lines = append(lines, fmt.Sprintf("%q: %q", detail.Key, detail.Value))
	}
	return strings.Join(lines, "\n")
}

var _ util.Model = (*entryPopup)(nil)
