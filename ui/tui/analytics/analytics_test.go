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
	h.Send(tea.WindowSizeMsg{Width: 120, Height: 30})
	h.Settle()
	return h
}

func TestAttentionOpensTheAccountsWithAFinding(t *testing.T) {
	f := &fake{}
	h := start(t, Attention(f.client()))
	s := screen(h)
	failing, untested := strings.Index(s, "Keeps failing"), strings.Index(s, "Unusual server, untested")
	if failing < 0 || untested < 0 || failing > untested {
		t.Fatalf("findings missing or not most serious first:\n%s", s)
	}
	h.Press("enter") // keeps failing
	awaitTitle(h, "Keeps failing: accounts")
	s = screen(h)
	if !strings.Contains(s, "root@db") || !strings.Contains(s, "timeout") || strings.Contains(s, "admin@router") {
		t.Fatalf("details should list db with the failure:\n%s", s)
	}
}

func TestServersDeployTheirAccounts(t *testing.T) {
	f := &fake{}
	h := start(t, Servers(f.client()))
	s := screen(h)
	for _, want := range []string{"OpenSSH", "10.0p2", "Dropbear", "2025.89", "unknown"} {
		if !strings.Contains(s, want) {
			t.Fatalf("servers page misses %q:\n%s", want, s)
		}
	}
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

func TestSystemKeysRotateTheirAccounts(t *testing.T) {
	f := &fake{}
	h := start(t, SystemKeys(f.client()))
	if s := screen(h); strings.Index(s, "rsa") > strings.Index(s, "ed25519") {
		t.Fatalf("most used type should come first:\n%s", s)
	}
	h.Press("enter") // rsa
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

func TestAccountDetailsShowTheHostInfo(t *testing.T) {
	f := &fake{}
	h := start(t, Servers(f.client()))
	h.Press("down")
	h.Press("enter") // Dropbear
	await(h, "admin@router")
	h.Press("enter")
	await(h, "SSH server: SSH-2.0-dropbear_2025.89")
}

func TestKeyPages(t *testing.T) {
	f := &fake{}
	h := start(t, UserKeys(f.client()))
	s := screen(h)
	if !strings.Contains(s, "ssh-ed25519") || !strings.Contains(s, "ssh-dss") {
		t.Fatalf("algorithms missing:\n%s", s)
	}
	h.Press("down")
	h.Press("enter") // ssh-dss
	awaitTitle(h, "ssh-dss: keys")
	if s := screen(h); !strings.Contains(s, "museum") || strings.Contains(s, "alice") {
		t.Fatalf("ssh-dss keys:\n%s", s)
	}

	h = start(t, Expiry(f.client()))
	s = screen(h)
	expired, soon, never := strings.Index(s, "Expired"), strings.Index(s, "Within 30 days"), strings.Index(s, "Never")
	if expired < 0 || soon < expired || never < soon {
		t.Fatalf("expiry groups missing or out of order:\n%s", s)
	}
	h.Press("down")
	h.Press("enter") // within 30 days
	awaitTitle(h, "Within 30 days: keys")
	if s := screen(h); !strings.Contains(s, "bob") || strings.Contains(s, "museum") {
		t.Fatalf("soon expiring keys:\n%s", s)
	}
}
