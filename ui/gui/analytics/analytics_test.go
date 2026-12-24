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

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/client/stats"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// fake logs the calls that touch hosts.
type fake struct {
	mu  sync.Mutex
	log []string
}

func (f *fake) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log)
}

func (f *fake) client() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{
				{Id: 1, Username: "root", Host: "web", Port: 22, IsActive: true},
				{Id: 2, Username: "admin", Host: "router", Port: 22, IsActive: true},
			}, nil
		},
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return []client.Account{{Id: 2}}, nil },
		ListAccountHealth: func(context.Context) ([]client.AccountHealth, error) {
			return []client.AccountHealth{
				{Account: 1, Server: "OpenSSH", Version: "10.0p2", SystemKeyType: "ed25519"},
				{Account: 2, Server: "Dropbear", Version: "2025.89", Unusual: true, SystemKeyType: "rsa",
					Findings: []client.Finding{{"unusual_server", "dropbear_2025.89"}}},
			}, nil
		},
		ListServers: func(context.Context) ([]client.Server, error) {
			return []client.Server{{"OpenSSH", "10.0p2", false, []client.AccountId{1}}, {"Dropbear", "2025.89", true, []client.AccountId{2}}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			return []client.PublicKey{
				{Id: 1, Algorithm: "ssh-ed25519", Comment: "alice"},
				{Id: 2, Algorithm: "ssh-dss", Comment: "museum", ExpiresAt: time.Now().Add(-time.Hour)},
			}, nil
		},
		AccountHostInfo: func(context.Context, client.AccountId) ([]client.HostInfo, error) {
			return []client.HostInfo{{Label: i18n.RawText("SSH server"), Value: i18n.RawText("SSH-2.0-dropbear_2025.89")}}, nil
		},
		DeployAccounts: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccounts, ids ...client.AccountId) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.log = append(f.log, fmt.Sprintf("deploy %v", ids))
			return nil
		},
	}))
}

// find is the card and row labelled label.
func find(t *testing.T, p *Page, label string) (int, int) {
	t.Helper()
	for i, s := range p.sections {
		for j, e := range s.Entries {
			if e.Label == label {
				return i, j
			}
		}
	}
	t.Fatalf("no row %q", label)
	return 0, 0
}

func TestCardsExplainAndDeploy(t *testing.T) {
	f := &fake{}
	p := New(f.client())
	w := kittest.Window(t, nil, kittest.Page(p))
	kittest.Pump(t, w, func() bool { return p.sections != nil })
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	s := kittest.Texts(w)
	for _, want := range []string{"Attention", "SSH servers", "Dropbear 2025.89", "System keys", "User keys", "(1 weak)", "Key expiry", "What this means"} {
		if !strings.Contains(s, want) {
			t.Errorf("page misses %q:\n%s", want, s)
		}
	}

	// counting cards show 0, not a blank
	if !strings.Contains(s, "Later\n0") {
		t.Errorf("an empty expiry group shows no 0:\n%s", s)
	}

	i, j := find(t, p, "Dropbear 2025.89")
	kittest.Click(t, w, RowID(i, j))
	w.TestRender(nil)
	if !strings.Contains(kittest.Texts(w), "List Dropbear 2025.89") {
		t.Fatalf("explanation does not follow the selection:\n%s", kittest.Texts(w))
	}
	kittest.Click(t, w, OpenID)
	w.TestRender(nil)
	l, ok := p.list.(*sublist[stats.AccountRow])
	if !ok {
		t.Fatalf("list %T", p.list)
	}
	kittest.Pump(t, w, func() bool { return len(l.list.Table().Items()) == 1 })
	l.list.Table().Select("2")
	w.TestRender(nil)
	kittest.Click(t, w, DeployID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, run.CloseID) })
	kittest.Click(t, w, run.CloseID)
	if got := f.calls(); !slices.Equal(got, []string{"deploy [2]"}) {
		t.Fatalf("calls %v", got)
	}

	kittest.Click(t, w, InfoID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "SSH-2.0-dropbear_2025.89") })
	w.DialogDismiss()
	kittest.Click(t, w, BackID)
	w.TestRender(nil)
	if p.list != nil || !kittest.Shown(w, OpenID) {
		t.Fatal("back does not return to the cards")
	}
}

func TestListsKeys(t *testing.T) {
	p := New((&fake{}).client())
	w := kittest.Window(t, nil, kittest.Page(p))
	kittest.Pump(t, w, func() bool { return p.sections != nil })
	i, j := find(t, p, "ssh-dss")
	kittest.Click(t, w, RowID(i, j))
	w.TestRender(nil)
	kittest.Click(t, w, OpenID)
	w.TestRender(nil)
	l := p.list.(*sublist[client.PublicKey])
	kittest.Pump(t, w, func() bool { return len(l.list.Table().Items()) > 0 })
	if items := l.list.Table().Items(); len(items) != 1 || items[0].Comment != "museum" {
		t.Fatalf("ssh-dss keys %+v", items)
	}
	if !strings.Contains(kittest.Texts(w), "ssh-dss: keys") {
		t.Fatal("no title")
	}
}
