// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package analytics

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

// fake logs the calls that touch hosts.
type fake struct {
	mu  sync.Mutex
	log []string
}

func (f *fake) record(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, fmt.Sprintf(format, args...))
}

func (f *fake) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log)
}

var (
	web    = client.Account{Id: 1, Username: "root", Host: "web", Port: 22, Connector: "ssh", IsActive: true}
	router = client.Account{Id: 2, Username: "admin", Host: "router", Port: 22, Connector: "ssh", IsActive: true}
	db     = client.Account{Id: 3, Username: "root", Host: "db", Port: 22, Connector: "ssh", IsActive: true}
)

func (f *fake) client() client.Client {
	recent := time.Now().Add(-time.Hour)
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts:      func(context.Context) ([]client.Account, error) { return []client.Account{web, router, db}, nil },
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return []client.Account{router}, nil },
		ListAccountHealth: func(context.Context) ([]client.AccountHealth, error) {
			return []client.AccountHealth{
				{Account: 1, Server: "OpenSSH", Version: "10.0p2", SystemKeyType: "ed25519", LastContact: recent},
				{Account: 2, Server: "Dropbear", Version: "2025.89", Unusual: true, SystemKeyType: "rsa", LastContact: recent,
					Findings: []client.Finding{{connector.FindingUntested, "dropbear_2025.89"}, {connector.FindingUnusualServer, "dropbear_2025.89"}}},
				{Account: 3, SystemKeyType: "rsa", Failures: 4, FailureCategory: "timeout",
					Findings: []client.Finding{{client.FindingFailing, "timeout"}}},
			}, nil
		},
		ListServers: func(context.Context) ([]client.Server, error) {
			return []client.Server{
				{"OpenSSH", "10.0p2", false, []client.AccountId{1}},
				{"Dropbear", "2025.89", true, []client.AccountId{2}},
				{"", "", false, []client.AccountId{3}},
			}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			return []client.PublicKey{
				{Id: 1, Algorithm: "ssh-ed25519", Comment: "alice"},
				{Id: 2, Algorithm: "ssh-dss", Comment: "museum", ExpiresAt: time.Now().Add(-time.Hour)},
				{Id: 3, Algorithm: "ssh-ed25519", Comment: "bob", ExpiresAt: time.Now().Add(24 * time.Hour)},
			}, nil
		},
		AccountHostInfo: func(context.Context, client.AccountId) ([]client.HostInfo, error) {
			return []client.HostInfo{{Label: i18n.RawText("SSH server"), Value: i18n.RawText("SSH-2.0-dropbear_2025.89")}}, nil
		},
		DeployAccounts: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccounts, ids ...client.AccountId) error {
			f.record("deploy %v", ids)
			return nil
		},
		RotateAccountKey: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
			f.record("rotate %d %q", id, keyType)
			return nil
		},
	}))
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func await(h *kittest.Harness, text string) {
	h.T.Helper()
	h.Await(func() bool { return strings.Contains(screen(h), text) })
}

func awaitTitle(h *kittest.Harness, title string) {
	h.T.Helper()
	h.Await(func() bool { return h.App.Title() == title })
}

func start(t *testing.T, page kit.Component) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	h := kittest.New(t, layout.NewRouter(page))
	h.Send(tea.WindowSizeMsg{Width: 120, Height: 40})
	h.Settle()
	return h
}

func TestPageShowsEveryTileAndExplains(t *testing.T) {
	f := &fake{}
	h := start(t, New(f.client()))
	await(h, "Keeps failing")
	s := screen(h)
	for _, want := range []string{"Attention", "SSH servers", "Dropbear 2025.89", "System keys", "User keys", "1 weak", "Key expiry",
		"What this means", "the last 3 times", "Red needs action soon"} {
		if !strings.Contains(s, want) {
			t.Errorf("page misses %q:\n%s", want, s)
		}
	}
	h.Press("tab") // SSH servers
	if s := screen(h); !strings.Contains(s, "reported at Keymaster's last login") {
		t.Fatalf("explanation does not follow the selection:\n%s", s)
	}
}

func TestPageOpensTheAccountsOfAFinding(t *testing.T) {
	f := &fake{}
	h := start(t, New(f.client()))
	await(h, "Keeps failing")
	h.Press("enter")
	awaitTitle(h, "Keeps failing: accounts")
	s := screen(h)
	if !strings.Contains(s, "root@db") || !strings.Contains(s, "timeout") || strings.Contains(s, "admin@router") {
		t.Fatalf("details should list db with the failure:\n%s", s)
	}
}

func TestPageDeploysTheAccountsOfAServer(t *testing.T) {
	f := &fake{}
	h := start(t, New(f.client()))
	await(h, "Dropbear")
	h.Press("tab")
	h.Press("down")
	h.Press("enter") // Dropbear
	awaitTitle(h, "Dropbear 2025.89: accounts")
	h.Press("m")
	h.Press("1") // deploy keys
	await(h, "succeeded")
	if got := f.calls(); !slices.Equal(got, []string{"deploy [2]"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestPageRotatesTheAccountsOfAKeyType(t *testing.T) {
	f := &fake{}
	h := start(t, New(f.client()))
	await(h, "System keys")
	h.Press("tab")
	h.Press("tab")
	h.Press("enter") // rsa, the most used
	awaitTitle(h, "rsa: accounts")
	h.Press("ctrl+a")
	h.Press("m")
	h.Press("2") // rotate
	await(h, "Same type as now")
	h.Press("down")
	h.Press("enter") // ed25519
	await(h, "succeeded")
	if got := f.calls(); !slices.Equal(got, []string{`rotate 2 "ed25519"`, `rotate 3 "ed25519"`}) {
		t.Fatalf("calls %v", got)
	}
}

func TestPageOpensKeys(t *testing.T) {
	f := &fake{}
	h := start(t, New(f.client()))
	await(h, "User keys")
	press(h, "tab", 3)
	h.Press("down")
	h.Press("enter") // ssh-dss
	awaitTitle(h, "ssh-dss: keys")
	if s := screen(h); !strings.Contains(s, "museum") || strings.Contains(s, "alice") {
		t.Fatalf("ssh-dss keys:\n%s", s)
	}

	h = start(t, New(f.client()))
	await(h, "Key expiry")
	press(h, "tab", 4)
	h.Press("down")
	h.Press("enter") // within 30 days
	awaitTitle(h, "Within 30 days: keys")
	if s := screen(h); !strings.Contains(s, "bob") || strings.Contains(s, "museum") {
		t.Fatalf("soon expiring keys:\n%s", s)
	}
}

// On a small screen the tiles scroll to keep the selection in view.
func TestPageScrollsOnSmallScreens(t *testing.T) {
	f := &fake{}
	i18n.SetLang("en")
	h := kittest.New(t, layout.NewRouter(New(f.client())))
	h.Send(tea.WindowSizeMsg{Width: 58, Height: 21})
	await(h, "Keeps failing")
	press(h, "down", 30) // to the last row
	s := screen(h)
	if !strings.Contains(s, "no expiry date") || !strings.Contains(s, "Never") {
		t.Fatalf("last row not in view:\n%s", s)
	}
	lines := strings.Split(s, "\n")
	if len(lines) > 21 {
		t.Errorf("%d lines", len(lines))
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > 58 {
			t.Errorf("line too wide (%d): %q", w, l)
		}
	}
}

func press(h *kittest.Harness, k string, n int) {
	for range n {
		h.Press(k)
	}
}
