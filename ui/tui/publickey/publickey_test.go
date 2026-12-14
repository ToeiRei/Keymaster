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
	"github.com/toeirei/keymaster/v2/ui/tui/links"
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
		WithTransaction:   func(ctx context.Context, fn func(context.Context, client.Client) error) error { return fn(ctx, cl) },
		ListAccounts:      func(context.Context) ([]client.Account, error) { return f.accounts, nil },
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return f.accounts[:1], nil },
		DeployAccounts: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccounts, ids ...client.AccountId) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.record("deploy %v", ids)
			return nil
		},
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
		CreatePublicKey: func(_ context.Context, key, comment, description string, expires time.Time) (client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.record("create %s | %s", key, comment)
			alg, data, _ := strings.Cut(key, " ")
			k := client.PublicKey{client.PublicKeyId(len(f.keys) + 1), alg, data, comment, description, expires, nil, false}
			f.keys = append(f.keys, k)
			return k, nil
		},
		UpdatePublicKey: func(_ context.Context, id client.PublicKeyId, comment, description string, expires time.Time) (client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			i := slices.IndexFunc(f.keys, func(k client.PublicKey) bool { return k.Id == id })
			k := &f.keys[i]
			k.Comment, k.Description, k.ExpiresAt = comment, description, expires
			return *k, nil
		},
		SetPublicKeyAllAccounts: func(_ context.Context, id client.PublicKeyId, on bool) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			i := slices.IndexFunc(f.keys, func(k client.PublicKey) bool { return k.Id == id })
			if on != f.keys[i].AllAccounts {
				f.record("all accounts %d %v", id, on)
			}
			f.keys[i].AllAccounts = on
			return nil
		},
		ListTags: func(context.Context) ([]client.Tag, error) { return nil, nil },
		SetPublicKeyTags: func(_ context.Context, id client.PublicKeyId, tags []string) error {
			if len(tags) > 0 {
				f.record("tags %d %s", id, strings.Join(tags, ","))
			}
			return nil
		},
		ListRules: func(context.Context, bool) ([]client.Rule, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			var rules []client.Rule
			for _, k := range f.keys {
				if k.AllAccounts {
					rules = append(rules, client.Rule{Id: client.RuleId(len(rules) + 1), PublicKeyId: k.Id})
				}
			}
			return rules, nil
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
	return []client.Account{{Id: 1, Username: "root", Host: "alpha", IsActive: true}, {Id: 2, Username: "deploy", Host: "beta", IsActive: true}}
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

func TestEditShowsAccountLinks(t *testing.T) {
	expires := time.Date(2030, 1, 2, 3, 4, 0, 0, time.UTC)
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}},
		links:    []client.Link{{1, 1, time.Time{}}, {2, 1, expires}},
	}
	h := startList(t, f)
	h.Press("e")
	if s := screen(h); !strings.Contains(s, "2 linked") {
		t.Fatalf("edit form misses the account links:\n%s", s)
	}
	press(h, "tab", 5) // to the accounts, past the tags
	h.Press("enter")
	h.Settle()
	if s := screen(h); !strings.Contains(s, "root@alpha") || !strings.Contains(s, links.FormatTime(expires)) {
		t.Fatalf("links page misses accounts or expiry:\n%s", s)
	}
}

func TestLinkPageAppliesToForm(t *testing.T) {
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}},
		links:    []client.Link{{2, 1, time.Time{}}},
	}
	h := startList(t, f)
	h.Press("e")
	press(h, "tab", 5) // to the accounts, past the tags
	h.Press("enter")
	h.Settle()
	h.Press("down") // the first unlinked account
	h.Press("enter")
	h.Type("203001020304")
	h.Press("ctrl+s") // the expiry popup
	h.Press("ctrl+s") // apply
	h.Settle()
	if s := screen(h); !strings.Contains(s, "2 linked") {
		t.Fatalf("form should hold the new link:\n%s", s)
	}
	h.Press("ctrl+s")
	h.Settle()
	if !slices.Equal(f.log, []string{"link 1"}) {
		t.Fatalf("changes %v", f.log)
	}
	want := time.Date(2030, 1, 2, 3, 4, 0, 0, time.Local)
	if !slices.ContainsFunc(f.links, func(l client.Link) bool { return l.AccountId == 1 && l.ExpiresAt.Equal(want) }) {
		t.Fatalf("links %v", f.links)
	}
}

func TestLinkPageUnchangedKeepsForm(t *testing.T) {
	expires := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}},
		links:    []client.Link{{2, 1, expires}},
	}
	h := startList(t, f)
	h.Press("e")
	press(h, "tab", 5) // to the accounts, past the tags
	h.Press("enter")
	h.Settle()
	h.Press("enter")  // the expiry popup
	h.Press("ctrl+s") // save it unchanged
	h.Press("ctrl+s") // apply: nothing changed
	h.Press("esc")    // the form is unchanged too: leaves without asking
	if s := screen(h); strings.Contains(s, "Discard") || !strings.Contains(s, "me@host") {
		t.Fatalf("an unchanged link page must leave the form unchanged:\n%s", s)
	}
}

func TestLinkPageCancelDropsChanges(t *testing.T) {
	f := &fake{accounts: someAccounts(), keys: []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}}}
	h := startList(t, f)
	h.Press("e")
	press(h, "tab", 5) // to the accounts, past the tags
	h.Press("enter")
	h.Settle()
	h.Press("space")
	h.Press("esc")
	if s := screen(h); !strings.Contains(s, "none") {
		t.Fatalf("esc should leave without the change:\n%s", s)
	}
}

func press(h *kittest.Harness, k string, n int) {
	for range n {
		h.Press(k)
	}
}
