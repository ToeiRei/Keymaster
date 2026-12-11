// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package content

import (
	"fmt"
	"os/exec"
	"runtime"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/internal/core"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/popup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
)

type issueOpenResult struct {
	url string
	err error
}

func openIssue(kind, version, database string) tea.Cmd {
	return launchIssue(kind, version, database, openBrowser)
}

func launchIssue(kind, version, database string, open func(string) error) tea.Cmd {
	return func() tea.Msg {
		url, err := core.IssueReportURL(kind, version, runtime.GOOS+"/"+runtime.GOARCH, database)
		if err != nil {
			return issueOpenResult{err: err}
		}
		return issueOpenResult{url: url, err: open(url)}
	}
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux", "freebsd", "openbsd", "netbsd":
		cmd = exec.Command("xdg-open", url)
	default:
		return fmt.Errorf("browser opening is not supported on %s", runtime.GOOS)
	}
	return cmd.Run()
}

func issueResultCmd(result issueOpenResult) tea.Cmd {
	if result.err == nil {
		return nil
	}
	if result.url == "" {
		return messagepopup.Open(messagepopup.Error, i18n.Text("report.failed", result.err), nil)
	}
	return popup.Open(util.ModelPointer(newReportPopup(result.url, result.err)))
}

type reportCopyResult struct{ err error }

type reportPopup struct {
	url      string
	status   string
	viewport viewport.Model
	size     util.Size
	focused  bool
}

func newReportPopup(url string, err error) *reportPopup {
	return &reportPopup{
		url:      url,
		status:   i18n.T("report.browser_failed", err),
		viewport: viewport.New(1, 1),
	}
}

type reportKeyMap struct{}

func reportCopyKey() key.Binding {
	return key.NewBinding(key.WithKeys("c"), key.WithHelp("c", i18n.T("report.copy")))
}

func (reportKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{keys.LineUp(), keys.LineDown(), reportCopyKey(), keys.Close()}
}

func (k reportKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{k.ShortHelp(), {keys.PageUp(), keys.PageDown(), keys.GotoTop(), keys.GotoBottom()}}
}

func (m *reportPopup) Init() tea.Cmd { return nil }

func (m *reportPopup) Update(msg tea.Msg) tea.Cmd {
	if m.size.UpdateFromMsg(msg) {
		m.resize()
		return nil
	}
	switch msg := msg.(type) {
	case reportCopyResult:
		if msg.err != nil {
			m.status = i18n.T("report.copy_failed", msg.err)
		} else {
			m.status = i18n.T("report.copied")
		}
		m.resize()
	case tea.KeyMsg:
		if !m.focused {
			return nil
		}
		switch {
		case key.Matches(msg, keys.Close()):
			return popup.Close()
		case key.Matches(msg, reportCopyKey()):
			return func() tea.Msg { return reportCopyResult{err: clipboard.WriteAll(m.url)} }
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

func (m *reportPopup) resize() {
	m.viewport.Width = max(1, min(m.size.Width, 100))
	m.viewport.Height = max(1, m.size.Height-1)
	m.viewport.SetContent(ansi.Hardwrap(m.status+"\n\n"+i18n.T("report.manual")+"\n\n"+m.url, m.viewport.Width, true))
	m.viewport.SetYOffset(m.viewport.YOffset)
}

func (m *reportPopup) View() string {
	if m.size.Width <= 0 || m.size.Height <= 0 {
		return ""
	}
	if m.size.Height == 1 {
		return m.viewport.View()
	}
	return lipgloss.JoinVertical(lipgloss.Left, ansi.Truncate(i18n.T("report.title"), m.viewport.Width, ""), m.viewport.View())
}

func (m *reportPopup) Focus(parent help.KeyMap) tea.Cmd {
	m.focused = true
	return util.AnnounceKeyMapCmd(parent, reportKeyMap{})
}

func (m *reportPopup) Blur() { m.focused = false }

var _ util.Model = (*reportPopup)(nil)
