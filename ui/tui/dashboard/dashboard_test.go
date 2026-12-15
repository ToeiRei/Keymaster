// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/auditdisplay"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/tiles"
)

func styles() *theme.Styles { return theme.NewStyles(theme.Builtin()[0].Palette(true)) }

func sample() *Data {
	logs := make([]client.AuditLog, 25)
	for i := range logs {
		logs[i] = client.AuditLog{Timestamp: time.Date(2026, 12, 1, 10, i, 0, 0, time.UTC), Action: "account.deploy"}
	}
	return &Data{
		Accounts: 42, ActiveAccounts: 38, PublicKeys: 17, AllAccountsKeys: 3,
		ExpiredKeys: 1, ExpiringKeys: 2, WeakKeys: 1, UpToDate: 36, Outdated: 6,
		Findings: []Count{{client.FindingFailing, 2}, {client.FindingStale, 1}, {"unusual_server", 3}},
		Releases: []Release{
			{"OpenSSH", "10.0p2", false, 30}, {"OpenSSH", "9.2p1", false, 6}, {"Dropbear", "2025.89", true, 2},
			{"TinySSH", "", true, 1}, {"wolfSSH", "1.4.12", true, 1}, {"OpenSSH", "8.4p1", false, 1},
		},
		UnknownServers: 1,
		AuditLogs:      logs,
		Formatter:      auditdisplay.New(nil, nil),
	}
}

// The layout fills the space it has and never draws past it; on small
// screens tiles go compact and the least important ones go first.
func TestRenderFits(t *testing.T) {
	i18n.SetLang("en")
	for _, tc := range []struct {
		w, h     int
		want     []string
		dontWant []string
	}{
		{58, 21, []string{"Attention", "Keeps failing", "need a deploy", "42 accounts"}, nil},
		{100, 30, []string{"┌─ Attention", "┌─ SSH servers", "Dropbear 2025.89", "Recent Activity"}, nil},
		{160, 45, []string{"┌─ Deployment", "wolfSSH 1.4.12", "not seen yet: 1", "Recent Activity"}, nil},
		{40, 6, []string{"Attention"}, []string{"Recent Activity"}},
	} {
		out := ansi.Strip(render(styles(), sample(), "", tc.w, tc.h))
		lines := strings.Split(out, "\n")
		if len(lines) > tc.h {
			t.Errorf("%dx%d: %d lines:\n%s", tc.w, tc.h, len(lines), out)
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > tc.w {
				t.Errorf("%dx%d: line too wide (%d): %q", tc.w, tc.h, w, l)
			}
		}
		for _, s := range tc.want {
			if !strings.Contains(out, s) {
				t.Errorf("%dx%d: misses %q:\n%s", tc.w, tc.h, s, out)
			}
		}
		for _, s := range tc.dontWant {
			if strings.Contains(out, s) {
				t.Errorf("%dx%d: should leave out %q:\n%s", tc.w, tc.h, s, out)
			}
		}
	}
}

// Activity shows the newest entries, oldest of them first.
func TestActivityShowsTheNewest(t *testing.T) {
	logs := []client.AuditLog{{Action: "c"}, {Action: "b"}, {Action: "a"}}
	if got := fmt.Sprint(recent(logs, 2)); got != fmt.Sprint([]client.AuditLog{{Action: "b"}, {Action: "c"}}) {
		t.Errorf("recent() = %v", got)
	}
}

func TestBar(t *testing.T) {
	st := styles()
	for _, tc := range []struct{ n, total, width, filled int }{
		{0, 10, 10, 0}, {10, 10, 10, 10}, {1, 100, 10, 1}, {5, 10, 4, 2}, {0, 0, 5, 0},
	} {
		got := ansi.Strip(tiles.Bar(st, tc.n, tc.total, tc.width))
		if strings.Count(got, "█") != tc.filled || ansi.StringWidth(got) != tc.width {
			t.Errorf("bar(%d, %d, %d) = %q, want %d filled", tc.n, tc.total, tc.width, got, tc.filled)
		}
	}
}

func TestCountFindings(t *testing.T) {
	health := []client.AccountHealth{
		{Findings: []client.Finding{{"unusual_server", ""}, {client.FindingFailing, ""}}},
		{Findings: []client.Finding{{"unusual_server", ""}}},
		{},
	}
	want := []Count{{client.FindingFailing, 1}, {"unusual_server", 2}}
	if got := countFindings(health); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("countFindings() = %v, want %v", got, want)
	}
}
