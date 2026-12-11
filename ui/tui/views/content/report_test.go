// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package content

import (
	"errors"
	"net/url"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/ui/tui/components/menu"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
)

func TestLaunchIssueAndFailure(t *testing.T) {
	failure := errors.New("browser unavailable")
	var opened string
	result := launchIssue("bug", "test-version", "sqlite", func(link string) error {
		opened = link
		return failure
	})().(issueOpenResult)
	if !errors.Is(result.err, failure) || result.url != opened {
		t.Fatalf("unexpected launch result: %+v", result)
	}
	u, err := url.Parse(opened)
	if err != nil {
		t.Fatal(err)
	}
	body := u.Query().Get("body")
	for _, want := range []string{"test-version", runtime.GOOS + "/" + runtime.GOARCH, "sqlite"} {
		if !strings.Contains(body, want) {
			t.Errorf("draft missing %q: %s", want, body)
		}
	}
	if issueResultCmd(result) == nil {
		t.Fatal("browser failure did not open a fallback")
	}
	if issueResultCmd(issueOpenResult{url: opened}) != nil {
		t.Fatal("successful browser launch opened an error popup")
	}
}

func TestReportMenuSelections(t *testing.T) {
	m := New(nil, false, "test-version", "mysql", "", nil, nil)
	for _, tc := range []struct{ id, template string }{
		{"report.bug", "bug_report.md"},
		{"report.feature", "feature_request.md"},
	} {
		// Confirm the selected route supplies the same report metadata without
		// starting a real browser.
		if m.Update(menu.ItemSelected{Id: tc.id}) == nil {
			t.Fatalf("%s did not launch a report", tc.id)
		}
		kind := strings.TrimPrefix(tc.id, "report.")
		result := launchIssue(kind, m.version, m.databaseType, func(string) error { return nil })().(issueOpenResult)
		u, err := url.Parse(result.url)
		if err != nil || u.Query().Get("template") != tc.template || !strings.Contains(u.Query().Get("body"), "Database: mysql") {
			t.Fatalf("%s generated unexpected URL: %q, %v", tc.id, result.url, err)
		}
	}
}

func TestReportFallbackShowsCompleteURLAndCopyErrors(t *testing.T) {
	link := "https://example.com/?" + strings.Repeat("a", 160) + "end"
	m := newReportPopup(link, errors.New("no browser"))
	m.Focus(util.EmptyKeyMap{})
	m.Update(tea.WindowSizeMsg{Width: 25, Height: 2})
	var rendered strings.Builder
	for i := 0; i < m.viewport.TotalLineCount(); i++ {
		rendered.WriteString(strings.TrimSpace(m.viewport.View()))
		m.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	if !strings.Contains(rendered.String(), link) {
		t.Fatalf("fallback truncated URL: %q", rendered.String())
	}
	m.Update(reportCopyResult{err: errors.New("no clipboard")})
	if !strings.Contains(m.status, "no clipboard") {
		t.Fatalf("clipboard failure was not displayed: %q", m.status)
	}
	m.Update(reportCopyResult{})
	if !strings.Contains(m.status, "copied") {
		t.Fatalf("clipboard success was not displayed: %q", m.status)
	}
	if m.Update(tea.KeyMsg{Type: tea.KeyEsc}) == nil {
		t.Fatal("escape did not close the fallback")
	}
}
