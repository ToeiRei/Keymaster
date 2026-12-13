// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"maps"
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
	"github.com/toeirei/keymaster/v2/ui/tui/next/links"
	"golang.org/x/crypto/ssh"
)

// fake keeps keys and links in memory and logs link changes.
type fake struct {
	mu       sync.Mutex
	keys     []client.PublicKey
	links    []client.Link
	accounts []client.Account
	log      []string
}

func TestListLinksError(t *testing.T) {
	want := errors.New("list links failed")
	base := (&fake{}).client()
	cl := mock.NewClient(mock.WitchBaseClient(base), mock.WitchOverwrites(mock.ClientOverwrites{
		ListLinks: func(context.Context, bool) ([]client.Link, error) { return nil, want },
	}))
	if _, err := (&store{cl: cl}).list(context.Background()); !errors.Is(err, want) {
		t.Fatalf("list error = %v, want %v", err, want)
	}
}

func (f *fake) record(format string, args ...any) {
	f.log = append(f.log, fmt.Sprintf(format, args...))
}

func (f *fake) client() client.Client {
	var cl client.Client
	cl = mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		WithTransaction: func(ctx context.Context, fn func(context.Context, client.Client) error) error { return fn(ctx, cl) },
		ListAccounts:    func(context.Context) ([]client.Account, error) { return f.accounts, nil },
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return slices.Clone(f.keys), nil
		},
		ListLinks: func(context.Context, bool) ([]client.Link, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return slices.Clone(f.links), nil
		},
		CreatePublicKey: func(_ context.Context, key, comment, description string, global bool, expires time.Time) (client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.record("create %s | %s", key, comment)
			alg, data, _ := strings.Cut(key, " ")
			k := client.PublicKey{client.PublicKeyId(len(f.keys) + 1), alg, data, comment, description, global, expires}
			f.keys = append(f.keys, k)
			return k, nil
		},
		UpdatePublicKey: func(_ context.Context, id client.PublicKeyId, comment, description string, global bool, expires time.Time) (client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			i := slices.IndexFunc(f.keys, func(k client.PublicKey) bool { return k.Id == id })
			k := &f.keys[i]
			k.Comment, k.Description, k.IsGlobal, k.ExpiresAt = comment, description, global, expires
			return *k, nil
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
		SetLinksForPublicKey: func(_ context.Context, id client.PublicKeyId, accounts map[client.AccountId]time.Time) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			had := map[client.AccountId]time.Time{}
			for _, l := range f.links {
				if l.PublicKeyId == id {
					had[l.AccountId] = l.ExpiresAt
				}
			}
			f.links = slices.DeleteFunc(f.links, func(l client.Link) bool { return l.PublicKeyId == id })
			all := maps.Clone(had)
			maps.Copy(all, accounts)
			for _, a := range slices.Sorted(maps.Keys(all)) {
				expires, want := accounts[a]
				old, ok := had[a]
				switch {
				case want && !ok:
					f.record("link %d", a)
				case want && !old.Equal(expires):
					f.record("expire %d", a)
				case !want:
					f.record("unlink %d", a)
				}
				if want {
					f.links = append(f.links, client.Link{a, id, expires})
				}
			}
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

func someAccounts() []client.Account {
	return []client.Account{{Id: 1, Username: "root", Host: "alpha"}, {Id: 2, Username: "deploy", Host: "beta"}}
}

func TestParseKey(t *testing.T) {
	k, err := parseKey(`from="10.0.0.1" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINTFBhuBxGgrJ6DPxkWc2deJLrYKQ/c90QYLbEeKp8PY jannes@laptop work key`)
	if err != nil || k != (authorizedKey{"ssh-ed25519", "AAAAC3NzaC1lZDI1NTE5AAAAINTFBhuBxGgrJ6DPxkWc2deJLrYKQ/c90QYLbEeKp8PY", "jannes@laptop work key"}) {
		t.Fatalf("got %+v %v", k, err)
	}
	if k.String() != "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINTFBhuBxGgrJ6DPxkWc2deJLrYKQ/c90QYLbEeKp8PY jannes@laptop work key" {
		t.Fatalf("String: %q", k.String())
	}
	if _, err := parseKey("ssh-ed25519"); err == nil {
		t.Fatal("a line without data must fail")
	}
}

func TestSetAccountsKeepsExpiry(t *testing.T) {
	soon := time.Now().Add(time.Hour)
	f := &fake{links: []client.Link{{1, 7, time.Time{}}, {2, 7, soon}, {3, 7, soon}}}
	if err := setAccounts(context.Background(), f.client(), 7, []int{4, 2}, []int{1}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.log, []string{"unlink 1", "link 4"}) {
		t.Fatalf("changes %v", f.log)
	}
	want := []client.Link{{2, 7, soon}, {3, 7, soon}, {4, 7, time.Time{}}}
	if !slices.EqualFunc(f.links, want, func(a, b client.Link) bool { return a.AccountId == b.AccountId && a.ExpiresAt.Equal(b.ExpiresAt) }) {
		t.Fatalf("links %v", f.links)
	}
}

func TestCreateTakesCommentFromKey(t *testing.T) {
	f := &fake{accounts: someAccounts()}
	h := startList(t, f)
	h.Press("a")
	h.Type("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILtcZySCsNzKkaIaTtY7Fa/eiqE3jacs0Bs0lYnW591q me@host")
	h.Press("ctrl+s")
	h.Settle()
	if !slices.Equal(f.log, []string{"create ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILtcZySCsNzKkaIaTtY7Fa/eiqE3jacs0Bs0lYnW591q | me@host"}) {
		t.Fatalf("changes %v", f.log)
	}
	if s := screen(h); !strings.Contains(s, "me@host") || !strings.Contains(s, "never") {
		t.Fatalf("list misses the new key:\n%s", s)
	}
}

func TestCreateWarnsAboutWeakKey(t *testing.T) {
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(&weak.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{accounts: someAccounts()}
	h := startList(t, f)
	h.Press("a")
	h.Type(strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " old@host")
	h.Press("ctrl+s")
	h.Settle()
	if s := screen(h); !strings.Contains(s, "shorter than 2048 bits") || len(f.log) != 0 {
		t.Fatalf("no question before saving: %v\n%s", f.log, s)
	}
	h.Press("right")
	h.Press("enter")
	h.Settle()
	if len(f.log) != 1 || !strings.HasPrefix(f.log[0], "create ssh-rsa ") {
		t.Fatalf("save anyway did not save: %v", f.log)
	}
}

func TestEditShowsAccountChips(t *testing.T) {
	expires := time.Date(2030, 1, 2, 3, 4, 0, 0, time.UTC)
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}},
		links:    []client.Link{{1, 1, time.Time{}}, {2, 1, expires}},
	}
	h := startList(t, f)
	h.Press("e")
	s := screen(h)
	if !strings.Contains(s, "root@alpha") || !strings.Contains(s, "deploy@beta:0 · until "+links.FormatTime(expires)) {
		t.Fatalf("edit form misses account chips:\n%s", s)
	}
}

func TestAccountsPageLinks(t *testing.T) {
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}},
		links:    []client.Link{{2, 1, time.Time{}}},
	}
	h := startList(t, f)
	h.Press("l")
	h.Settle()
	s := screen(h)
	if !strings.Contains(s, "alpha") || !strings.Contains(s, "[x]") {
		t.Fatalf("accounts page misses accounts or link state:\n%s", s)
	}
	h.Press("space")
	h.Press("ctrl+s")
	h.Settle()
	if !slices.Equal(f.log, []string{"link 1"}) {
		t.Fatalf("changes %v", f.log)
	}
	if s := screen(h); !strings.Contains(s, "2/2") {
		t.Fatalf("list not reloaded after linking:\n%s", s)
	}
}

func TestNoAccountsToLink(t *testing.T) {
	f := &fake{keys: []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}}}
	h := startList(t, f)
	h.Press("e")
	press(h, "tab", 4)
	h.Press("enter") // [+]
	if s := screen(h); !strings.Contains(s, "There are no accounts yet") || strings.Contains(s, "linked already") {
		t.Fatalf("chips should say there are no accounts:\n%s", s)
	}
	h.Press("enter") // ok
	h.Press("esc")   // leave the unchanged form
	h.Press("l")
	h.Settle()
	if s := screen(h); !strings.Contains(s, "There are no accounts yet") {
		t.Fatalf("accounts page should say there are no accounts:\n%s", s)
	}
}

func press(h *kittest.Harness, k string, n int) {
	for range n {
		h.Press(k)
	}
}
