// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

// fake logs the calls that change something.
type fake struct {
	mu         sync.Mutex
	accounts   []client.Account
	keys       []client.PublicKey
	links      []client.Link
	inspection client.HostInspection
	failOp     error
	log        []string
	copied     string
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

func (f *fake) client() client.Client {
	var cl client.Client
	cl = mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		WithTransaction:   func(ctx context.Context, fn func(context.Context, client.Client) error) error { return fn(ctx, cl) },
		ListAccounts:      func(context.Context) ([]client.Account, error) { return f.accounts, nil },
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return nil, nil },
		ListPublicKeys:    func(context.Context) ([]client.PublicKey, error) { return f.keys, nil },
		ListConnectorKeys: func(context.Context) ([]string, error) { return []string{"ssh"}, nil },
		ListLinksForAccount: func(_ context.Context, id client.AccountId, _ bool) ([]client.Link, error) {
			var out []client.Link
			for _, l := range f.links {
				if l.AccountId == id {
					out = append(out, l)
				}
			}
			return out, nil
		},
		ListPublicKeysLinkedToAccount: func(context.Context, client.AccountId, bool) ([]client.PublicKey, error) { return nil, nil },
		UpdateAccount: func(_ context.Context, id client.AccountId, user, host string, port int, description, connector string, secret map[string]string) (client.Account, error) {
			f.record("update %s@%s:%d %s", user, host, port, connector)
			return client.Account{Id: id, Username: user, Host: host, Port: port, Connector: connector, IsActive: true}, nil
		},
		DeleteLink: func(_ context.Context, a client.AccountId, k client.PublicKeyId) error {
			f.record("unlink %d", k)
			return nil
		},
		DecommissionAccount: func(context.Context, client.UserRequester, chan<- client.DecommissionProgressAccount, client.AccountId, bool) error {
			f.record("decommission")
			return f.failOp
		},
		DeleteAccounts: func(_ context.Context, ids ...client.AccountId) error {
			f.record("delete %v", ids)
			return nil
		},
		InspectHost: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount, _, host string, port int, user string, cred *client.BootstrapCredentials) (client.HostInspection, error) {
			f.record("inspect %s@%s:%d agent=%v", user, host, port, cred.UseAgent)
			return f.inspection, nil
		},
		OnboardAccount: func(_ context.Context, _ chan<- client.ProgressAccount, _ client.OnboardingId, description string, selected []int) (client.Account, error) {
			f.record("onboard %v", selected)
			return client.Account{Username: "root", Host: "gamma", Port: 22}, nil
		},
		CancelOnboarding: func(id client.OnboardingId) { f.record("cancel onboarding %d", id) },
		CreateAccountTransfer: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount, _ client.AccountId, _ time.Duration, w io.Writer) error {
			_, err := io.WriteString(w, "PRIVATE-KEY")
			return err
		},
	}))
	return cl
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func start(t *testing.T, f *fake) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	copy := func(s string) error { f.copied = s; return nil }
	h := kittest.New(t, layout.NewRouter(New(f.client(), copy)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 45})
	h.Settle()
	return h
}

func oneAccount() *fake {
	return &fake{
		accounts: []client.Account{{Id: 1, Username: "root", Host: "alpha", Port: 22, Connector: "ssh", IsActive: true}},
		keys:     []client.PublicKey{{Id: 7, Algorithm: "ssh-ed25519", Comment: "me@host"}, {Id: 8, Comment: "ci", IsGlobal: true}},
		links:    []client.Link{{1, 7, time.Time{}}},
	}
}

func TestEditShowsKeysAndSaves(t *testing.T) {
	f := oneAccount()
	h := start(t, f)
	h.Press("e")
	s := screen(h)
	if !strings.Contains(s, "me@host (ssh-ed25519)") || !strings.Contains(s, "ssh") {
		t.Fatalf("edit form misses key chip or connector:\n%s", s)
	}
	h.Press("ctrl+s")
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"update root@alpha:22 ssh"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestDecommissionOffersDeleteAnyway(t *testing.T) {
	f := oneAccount()
	f.failOp = errors.New("host unreachable")
	h := start(t, f)
	h.Press("delete")
	h.Press("right")
	h.Press("enter") // remove from host and delete
	h.Settle()
	if s := screen(h); !strings.Contains(s, "host unreachable") {
		t.Fatalf("failure not shown:\n%s", s)
	}
	h.Press("right")
	h.Press("enter") // delete anyway
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"decommission", "delete [1]"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestOnboardWithAgent(t *testing.T) {
	f := oneAccount()
	f.inspection = client.HostInspection{Id: 3, Keys: []client.PublicKey{
		{Algorithm: "ssh-ed25519", Data: "AAAAkeepme01", Comment: "alice"},
		{Algorithm: "ssh-rsa", Data: "AAAAdropme02", Comment: "bob"},
	}}
	h := start(t, f)
	h.Press("a")
	h.Press("tab") // method → host
	h.Type("gamma")
	h.Press("ctrl+s")
	h.Settle()
	s := screen(h)
	if !strings.Contains(s, "…keepme01 alice") || !strings.Contains(s, "…dropme02 bob") {
		t.Fatalf("review misses the found keys:\n%s", s)
	}
	h.Press("tab") // first key → second key
	h.Press("space")
	h.Press("ctrl+s")
	h.Settle()
	want := []string{"inspect root@gamma:22 agent=true", "onboard [0]"}
	if got := f.calls(); !slices.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
	if s := screen(h); !strings.Contains(s, "is now managed by Keymaster") {
		t.Fatalf("no success message:\n%s", s)
	}
}

func TestOnboardBackCancelsSession(t *testing.T) {
	f := oneAccount()
	f.inspection = client.HostInspection{Id: 3}
	h := start(t, f)
	h.Press("a")
	h.Press("tab")
	h.Type("gamma")
	h.Press("ctrl+s")
	h.Settle()
	h.Press("esc") // back to the host step
	if got := f.calls(); !slices.Equal(got, []string{"inspect root@gamma:22 agent=true", "cancel onboarding 3"}) {
		t.Fatalf("calls %v", got)
	}
	if s := screen(h); !strings.Contains(s, "gamma") {
		t.Fatalf("host step lost its input:\n%s", s)
	}
}

func TestTransferShowsAndCopiesKey(t *testing.T) {
	f := oneAccount()
	h := start(t, f)
	h.Press("t")
	h.Press("right")
	h.Press("enter") // prepare transfer
	h.Settle()
	if s := screen(h); !strings.Contains(s, "PRIVATE-KEY") {
		t.Fatalf("key not shown:\n%s", s)
	}
	h.Press("c")
	if f.copied != "PRIVATE-KEY" {
		t.Fatalf("copied %q", f.copied)
	}
}
