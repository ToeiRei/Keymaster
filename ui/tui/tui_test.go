// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui_test

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
)

func mockClient() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Id: 1, Username: "root", Host: "a", IsActive: true}, {Id: 2, Username: "deploy", Host: "b"}}, nil
		},
		ListAccountsDirty: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Username: "deploy", Host: "b"}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			return []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519"}}, nil
		},
		ListTags: func(context.Context) ([]client.Tag, error) { return nil, nil },
		ListServers: func(context.Context) ([]client.Server, error) {
			return []client.Server{
				{"OpenSSH", "10.0p2", false, []client.AccountId{1}},
				{"Dropbear", "2025.89", true, []client.AccountId{2}},
			}, nil
		},
		ListAccountHealth: func(context.Context) ([]client.AccountHealth, error) {
			return []client.AccountHealth{
				{Account: 1, Server: "OpenSSH", Version: "10.0p2", SystemKeyType: "ed25519"},
				{Account: 2, Server: "Dropbear", Version: "2025.89", Unusual: true, Findings: []client.Finding{{"unusual_server", "dropbear_2025.89"}}},
			}, nil
		},
		ListRules:         func(context.Context, bool) ([]client.Rule, error) { return []client.Rule{{Id: 1, PublicKeyId: 1}}, nil },
		ListKeyAccounts:   func(context.Context, client.PublicKeyId, bool) ([]client.Account, error) { return nil, nil },
		ListConnectorKeys: func(context.Context) ([]string, error) { return []string{"ssh"}, nil },
		ListAccountKeys:   func(context.Context, client.AccountId, bool) ([]client.PublicKey, error) { return nil, nil },
		ListAuditLogs: func(context.Context, client.AuditLogId, int) ([]client.AuditLog, error) {
			return []client.AuditLog{
				{Timestamp: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Action: "ACCOUNT_CREATE"},
				{Timestamp: time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC), Action: "account.deploy", Details: client.AuditLogDetails{{"result", "error"}}},
			}, nil
		},
	}))
}

func start(t *testing.T, w, h int) *kittest.Harness {
	return startWith(t, w, h, nil)
}

func startWith(t *testing.T, w, h int, save func(tui.Prefs) error) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	r := tui.New(tui.Options{Client: mockClient(), Test: true, Prefs: tui.Prefs{Language: "en"}, SavePrefs: save})
	hn := kittest.New(t, r, r.Options()...)
	hn.Send(tea.WindowSizeMsg{Width: w, Height: h})
	return hn
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func menuFocused(h *kittest.Harness) bool { return h.App.Title() == i18n.T("menu.window_title") }

// clickMenu clicks the menu entry with the given label.
func clickMenu(t *testing.T, h *kittest.Harness, label string) {
	t.Helper()
	lines := strings.Split(screen(h), "\n")
	for y, l := range lines {
		if x := strings.Index(l, label); x >= 0 && x < 25 {
			h.Click(x, y)
			return
		}
	}
	t.Fatalf("menu entry %q not found:\n%s", label, screen(h))
}

func press(h *kittest.Harness, k string, n int) {
	for range n {
		h.Press(k)
	}
}

func TestDashboardKeepsMenuFocused(t *testing.T) {
	h := start(t, 100, 30)
	s := screen(h)
	for _, want := range []string{"Accounts & keys", "Account Create", "Verify", "Help", "reload", "quit"} {
		if !strings.Contains(s, want) {
			t.Errorf("screen misses %q", want)
		}
	}
	if !menuFocused(h) {
		t.Fatalf("menu not focused: %q", h.App.Title())
	}
	h.Click(60, 10) // on the dashboard
	if !menuFocused(h) {
		t.Fatalf("a click focused the dashboard: %q", h.App.Title())
	}
	h.Press("enter") // dashboard again
	if !menuFocused(h) {
		t.Fatalf("selecting the dashboard moved focus: %q", h.App.Title())
	}
}

// The dashboard names the most common SSH servers; the analytics page lists
// each release.
func TestServersOnDashboardAndPage(t *testing.T) {
	h := start(t, 100, 30)
	if s := screen(h); !strings.Contains(s, "OpenSSH 10.0p2") || !strings.Contains(s, "Dropbear 2025.89") {
		t.Fatalf("dashboard misses the servers:\n%s", s)
	}
	press(h, "down", 3)
	h.Press("enter") // analytics
	h.Settle()
	s := screen(h)
	if h.App.Title() != i18n.T("menu.analytics") || !strings.Contains(s, "2025.89") {
		t.Fatalf("servers page: %q\n%s", h.App.Title(), s)
	}
}

func TestPagesReplaceEachOther(t *testing.T) {
	h := start(t, 100, 30)
	h.Press("down")
	h.Press("enter") // public keys
	if h.App.Title() != i18n.T("menu.public_keys") {
		t.Fatalf("page not focused: %q", h.App.Title())
	}
	h.Press("esc")
	if !menuFocused(h) || !strings.Contains(screen(h), "ssh-ed25519") {
		t.Fatalf("esc should focus the menu and keep the page:\n%s", screen(h))
	}
	h.Press("down")
	h.Press("enter") // accounts
	h.Press("left")
	press(h, "up", 2)
	h.Press("enter") // dashboard
	if !menuFocused(h) || !strings.Contains(screen(h), "Accounts & keys") {
		t.Fatalf("dashboard not shown:\n%s", screen(h))
	}
	// a stacked router would need two backs; one page means esc does nothing
	h.Press("esc")
	if !strings.Contains(screen(h), "Accounts & keys") {
		t.Fatalf("pages were stacked:\n%s", screen(h))
	}
}

func TestNavigationGuardsUnsavedEdit(t *testing.T) {
	h := start(t, 100, 40)
	clickMenu(t, h, "Test")
	press(h, "down", 6)
	h.Press("enter") // crud
	time.Sleep(500 * time.Millisecond)
	h.Settle()
	if !strings.Contains(screen(h), "delta") {
		t.Fatalf("crud not loaded:\n%s", screen(h))
	}
	h.Press("e")
	h.Type("x")

	clickMenu(t, h, "Dashboard")
	if h.App.Layers() != 1 {
		t.Fatalf("guard not asked:\n%s", screen(h))
	}
	h.Press("esc") // keep
	if h.App.Layers() != 0 || strings.Contains(screen(h), "Accounts & keys") {
		t.Fatalf("keep should stay on the edit page:\n%s", screen(h))
	}

	clickMenu(t, h, "Dashboard")
	h.Press("right")
	h.Press("enter") // discard
	if h.App.Layers() != 0 || !strings.Contains(screen(h), "Accounts & keys") || !menuFocused(h) {
		t.Fatalf("discard should show the dashboard:\n%s", screen(h))
	}
}

func openSettings(t *testing.T, h *kittest.Harness) {
	t.Helper()
	clickMenu(t, h, i18n.T("menu.settings"))
}

// pick opens the focused select and picks the option n below the current,
// above for a negative n.
func pick(h *kittest.Harness, n int) {
	h.Press("enter")
	if n < 0 {
		press(h, "up", -n)
	} else {
		press(h, "down", n)
	}
	h.Press("enter")
}

func TestSettingsApplyAndSaveAtOnce(t *testing.T) {
	var saved []tui.Prefs
	h := startWith(t, 100, 30, func(p tui.Prefs) error { saved = append(saved, p); return nil })
	orig := h.App.Theme().Name
	openSettings(t, h)
	if h.App.Layers() != 0 || h.App.Title() != i18n.T("menu.settings") {
		t.Fatalf("settings page not focused: %q\n%s", h.App.Title(), screen(h))
	}
	pick(h, -1) // language: en is the last
	if len(saved) != 1 || saved[0].Language == "en" || i18n.GetLang() != saved[0].Language {
		t.Fatalf("language not saved at once: %v, lang %q", saved, i18n.GetLang())
	}
	h.Press("down")
	h.Press("right") // theme
	theme := h.App.Theme().Name
	if theme == orig || len(saved) != 2 || saved[1].Theme != theme {
		t.Fatalf("theme not applied and saved at once: %v, theme %q", saved, theme)
	}
	i18n.SetLang("en")
	clickMenu(t, h, "Dashboard")
	if h.App.Layers() != 0 || h.App.Theme().Name != theme {
		t.Fatalf("leaving must not ask and keep the theme:\n%s", screen(h))
	}
}

func TestHelpOpensAsMenuPopup(t *testing.T) {
	h := start(t, 100, 30)
	clickMenu(t, h, i18n.T("menu.help"))
	if h.App.Layers() != 1 || h.App.Title() != i18n.T("menu.help") || !strings.Contains(screen(h), i18n.T("report.bug")) {
		t.Fatalf("help popup not open: %q\n%s", h.App.Title(), screen(h))
	}
	h.Press("esc")
	if h.App.Layers() != 0 || !menuFocused(h) {
		t.Fatalf("esc should return to the menu")
	}
}

func TestDatabaseIsInTheMenu(t *testing.T) {
	h := start(t, 100, 30)
	clickMenu(t, h, "Database")
	if h.App.Layers() != 0 || h.App.Title() != i18n.T("database.title") || !strings.Contains(screen(h), i18n.T("database.action_restore")) {
		t.Fatalf("database page not shown: %q\n%s", h.App.Title(), screen(h))
	}
}

func TestSmallTerminals(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {30, 12}, {16, 5}} {
		h := start(t, size[0], size[1])
		lines := strings.Split(screen(h), "\n")
		if len(lines) != size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > size[0] {
				t.Errorf("%v: line too wide (%d): %q", size, w, l)
			}
		}
	}
}

func TestSettingsSavesDashboardActivity(t *testing.T) {
	var saved []tui.Prefs
	h := startWith(t, 100, 30, func(p tui.Prefs) error { saved = append(saved, p); return nil })
	if !strings.Contains(screen(h), i18n.TAuditAction("ACCOUNT_CREATE")) {
		t.Fatalf("unset activity must show everything:\n%s", screen(h))
	}
	openSettings(t, h)
	press(h, "down", 2) // activity
	pick(h, 2)
	if len(saved) != 1 || saved[0].Activity != client.AuditAttention {
		t.Fatalf("saved %v", saved)
	}
	clickMenu(t, h, "Dashboard")
	h.Settle()
	s := screen(h)
	if strings.Contains(s, i18n.TAuditAction("ACCOUNT_CREATE")) || !strings.Contains(s, i18n.TAuditAction("account.deploy")) {
		t.Fatalf("dashboard ignores the activity filter:\n%s", s)
	}
}

func TestMenuFitsLongEntriesBesideAPage(t *testing.T) {
	h := start(t, 100, 30)
	i18n.SetLang("de")
	t.Cleanup(func() { i18n.SetLang("en") })
	openSettings(t, h)
	if name := i18n.T("menu.public_keys"); !strings.Contains(screen(h), name) {
		t.Fatalf("%q cut off beside a focused page:\n%s", name, screen(h))
	}
}
