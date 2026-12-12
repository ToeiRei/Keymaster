// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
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

// fake keeps keys and links in memory.
type fake struct {
	mu       sync.Mutex
	keys     []client.PublicKey
	links    []client.Link
	accounts []client.Account
	created  []string
}

func (f *fake) client() client.Client {
	var cl client.Client
	cl = mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		WithTransaction: func(ctx context.Context, fn func(context.Context, client.Client) error) error { return fn(ctx, cl) },
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return slices.Clone(f.keys), nil
		},
		CreatePublicKey: func(_ context.Context, key, comment, description string, global bool, expires time.Time) (client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.created = append(f.created, key+" | "+comment)
			alg, data, _ := strings.Cut(key, " ")
			k := client.PublicKey{client.PublicKeyId(len(f.keys) + 1), alg, data, comment, description, global, expires}
			f.keys = append(f.keys, k)
			return k, nil
		},
		ListLinksForPublicKey: func(_ context.Context, id client.PublicKeyId, _ bool) ([]client.Link, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			var out []client.Link
			for _, l := range f.links {
				if l.PublicKeyId == id {
					out = append(out, l)
				}
			}
			return out, nil
		},
		ListAccountsLinkedToPublicKey: func(context.Context, client.PublicKeyId, bool) ([]client.Account, error) { return nil, nil },
		ListAccounts:                  func(context.Context) ([]client.Account, error) { return f.accounts, nil },
		CreateLink: func(_ context.Context, a client.AccountId, k client.PublicKeyId, _ time.Time) (client.Link, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			l := client.Link{AccountId: a, PublicKeyId: k}
			f.links = append(f.links, l)
			return l, nil
		},
		DeleteLink: func(_ context.Context, a client.AccountId, k client.PublicKeyId) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.links = slices.DeleteFunc(f.links, func(l client.Link) bool { return l.AccountId == a && l.PublicKeyId == k })
			return nil
		},
	}))
	return cl
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func startList(t *testing.T, f *fake) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	h := kittest.New(t, layout.NewRouter(New(f.client())))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	return h
}

func TestParseKey(t *testing.T) {
	alg, data, comment, err := parseKey("  ssh-ed25519 AAAAC3 jannes@laptop work key ")
	if err != nil || alg != "ssh-ed25519" || data != "AAAAC3" || comment != "jannes@laptop work key" {
		t.Fatalf("got %q %q %q %v", alg, data, comment, err)
	}
	if _, _, _, err := parseKey("ssh-ed25519"); err == nil {
		t.Fatal("a line without data must fail")
	}
}

func TestImportFillsCreateForm(t *testing.T) {
	f := &fake{}
	h := startList(t, f)
	h.Press("a")
	h.Press("ctrl+o")
	h.Type("ssh-ed25519 AAAAC3key me@host")
	h.Press("ctrl+s")
	h.Settle()
	s := screen(h)
	if !strings.Contains(s, "AAAAC3key") || !strings.Contains(s, "me@host") {
		t.Fatalf("import did not fill the form:\n%s", s)
	}
	h.Press("ctrl+s")
	h.Settle()
	if len(f.created) != 1 || f.created[0] != "ssh-ed25519 AAAAC3key | me@host" {
		t.Fatalf("created %v", f.created)
	}
	if s := screen(h); !strings.Contains(s, "me@host") || !strings.Contains(s, "never") {
		t.Fatalf("list misses the new key:\n%s", s)
	}
}

func TestHostsLinksAccounts(t *testing.T) {
	f := &fake{
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}},
		accounts: []client.Account{{Id: 1, Username: "root", Host: "alpha"}, {Id: 2, Username: "deploy", Host: "beta"}},
		links:    []client.Link{{AccountId: 2, PublicKeyId: 1}},
	}
	h := startList(t, f)
	h.Press("h")
	h.Settle()
	s := screen(h)
	if !strings.Contains(s, "alpha") || !strings.Contains(s, "[x]") {
		t.Fatalf("hosts page misses accounts or link state:\n%s", s)
	}
	h.Press("space")
	h.Press("ctrl+s")
	h.Settle()
	if len(f.links) != 2 {
		t.Fatalf("links %v", f.links)
	}
	if s := screen(h); !strings.Contains(s, "2/2") {
		t.Fatalf("list not reloaded after linking:\n%s", s)
	}
}
