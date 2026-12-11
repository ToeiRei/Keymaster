// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/help"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/tui/components/router"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/auditdisplay"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/popup"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
)

func TestEntryPopupShowsCompleteStoredEntryAndScrolls(t *testing.T) {
	longValue := strings.Repeat("A", 140) + "END-OF-VALUE"
	entry := client.AuditLog{
		Id: 42, Timestamp: time.Date(2026, 12, 4, 0, 53, 52, 123, time.UTC), Action: "account.verify",
		Metadata: client.AuditLogMetadata{Hostuser: "operator", Hostname: "workstation", Referer: "cli"},
		Details: client.AuditLogDetails{
			{Key: "accountId", Value: "1"}, {Key: "data", Value: longValue},
			{Key: "error", Value: "line one\nline two\x1b[31m"},
		},
	}
	m := newEntryPopup(entry, auditdisplay.New([]client.Account{{
		Id: 1, Username: "root", Host: "example.org", Port: 22, Description: "Web server",
	}}, nil))
	m.Focus(util.EmptyKeyMap{})
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 2})

	content := m.content()
	for _, want := range []string{
		"ID: 42", "2026-12-04T00:53:52.000000123Z", "Verify Account", `"account.verify"`,
		"operator", "workstation", "cli", `Summary: account="Web server (current)"`, `"accountId": "1"`, longValue, `line one\nline two\x1b[31m`,
	} {
		if !strings.Contains(content, want) {
			t.Errorf("content missing %q: %q", want, content)
		}
	}
	if strings.Contains(content, "\x1b") {
		t.Fatal("terminal escape was not escaped")
	}

	var rendered strings.Builder
	for i := 0; i < m.viewport.TotalLineCount(); i++ {
		rendered.WriteString(strings.TrimRight(m.viewport.View(), " "))
		m.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	if !strings.Contains(rendered.String(), longValue) {
		t.Fatalf("wrapped value was truncated: %q", rendered.String())
	}
	if !m.viewport.AtBottom() {
		t.Fatal("down key did not reach the bottom")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.viewport.AtBottom() {
		t.Fatal("up key did not scroll away from the bottom")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyHome})
	if !m.viewport.AtTop() {
		t.Fatal("home key did not return to the top")
	}
	m.Update(tea.WindowSizeMsg{Width: 16, Height: 4})
	if m.viewport.Width != 16 || m.viewport.Height != 3 {
		t.Fatalf("incorrect viewport after resize: %dx%d", m.viewport.Width, m.viewport.Height)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	if !strings.Contains(m.viewport.View(), "line two") {
		t.Fatalf("end key did not show final detail: %q", m.viewport.View())
	}
	if m.Update(tea.KeyMsg{Type: tea.KeyEsc}) == nil {
		t.Fatal("escape did not close the popup")
	}
}

func TestEnterOpensOnlySelectedLoadedEntry(t *testing.T) {
	m := New(nil, router.Controll{})
	m.focussed = true
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	if cmd := m.Update(enter); cmd != nil {
		t.Fatal("unloaded selection opened a popup")
	}
	m.cache[18] = client.AuditLog{Id: 19, Action: "account.create"}
	m.cache[19] = client.AuditLog{Id: 20, Action: "account.create"}
	m.cache[20] = client.AuditLog{Id: 21, Action: "account.verify"}
	m.total = 21
	m.selectedGlobal = 20
	host := &auditPopupTestHost{model: m}
	injector := popup.NewInjector(util.ModelPointer(host))
	injector.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	injector.Focus(util.EmptyKeyMap{})
	open := injector.Update(enter)
	if open == nil {
		t.Fatal("loaded selection did not open a popup")
	}
	injector.Update(open())
	if view := injector.View(); !strings.Contains(view, "Audit entry") || !strings.Contains(view, "ID: 21") {
		t.Fatalf("popup did not show the selected entry: %q", view)
	}
	close := injector.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if close == nil {
		t.Fatal("escape did not request closing the popup")
	}
	injector.Update(close())
	if view := injector.View(); strings.Contains(view, "Audit entry") {
		t.Fatalf("popup remained open: %q", view)
	}

	m.total = 0
	if cmd := m.Update(enter); cmd != nil {
		t.Fatal("empty log opened a cached entry")
	}
	m.total = 21
	m.err = errors.New("load failed")
	if cmd := m.Update(enter); cmd != nil {
		t.Fatal("error state opened a cached entry")
	}
}

// auditPopupTestHost pads the audit view as the surrounding TUI layout does.
type auditPopupTestHost struct {
	model *Model
	size  util.Size
}

func (h *auditPopupTestHost) Init() tea.Cmd { return h.model.Init() }
func (h *auditPopupTestHost) Update(msg tea.Msg) tea.Cmd {
	h.size.UpdateFromMsg(msg)
	return h.model.Update(msg)
}
func (h *auditPopupTestHost) View() string {
	return lipgloss.NewStyle().Width(h.size.Width).Height(h.size.Height).Render(h.model.View())
}
func (h *auditPopupTestHost) Focus(km help.KeyMap) tea.Cmd { return h.model.Focus(km) }
func (h *auditPopupTestHost) Blur()                        { h.model.Blur() }
