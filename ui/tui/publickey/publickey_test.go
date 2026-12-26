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
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"golang.org/x/crypto/ssh"
)

// fake keeps keys and rules in memory and logs changes.
type fake struct {
	mu       sync.Mutex
	keys     []client.PublicKey
	rules    []client.Rule
	accounts []client.Account
	log      []string
}

// TestMain keeps the tests off the real clipboard.
func TestMain(m *testing.M) {
	clipboard.Unsupported = true
	os.Exit(m.Run())
}

func TestListRulesError(t *testing.T) {
	want := errors.New("list rules failed")
	base := (&fake{}).client()
	cl := mock.NewClient(mock.WitchBaseClient(base), mock.WitchOverwrites(mock.ClientOverwrites{
		ListRules: func(context.Context, bool) ([]client.Rule, error) { return nil, want },
	}))
	if _, err := (&store{cl: cl}).list(context.Background()); !errors.Is(err, want) {
		t.Fatalf("list error = %v, want %v", err, want)
	}
}

func (f *fake) record(format string, args ...any) {
	f.log = append(f.log, fmt.Sprintf(format, args...))
}

func (f *fake) tagged(k client.PublicKey) {
	if len(k.Tags) > 0 {
		f.record("tags %d %s", k.Id, strings.Join(k.Tags, ","))
	}
}

func (f *fake) client() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts:      func(context.Context) ([]client.Account, error) { return f.accounts, nil },
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return f.accounts[:1], nil },
		DeployAccounts: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccounts, ids ...client.AccountId) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.record("deploy %v", ids)
			return nil
		},
		GetPublicKey: func(_ context.Context, id client.PublicKeyId) (client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.keys[slices.IndexFunc(f.keys, func(k client.PublicKey) bool { return k.Id == id })], nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return slices.Clone(f.keys), nil
		},
		AddPublicKey: func(_ context.Context, d client.NewPublicKey) (client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			k := client.PublicKey{client.PublicKeyId(len(f.keys) + 1), d.Algorithm, d.Data, d.Comment, d.Description, d.ExpiresAt, d.Tags}
			f.record("create %s %s | %s", k.Algorithm, k.Data, k.Comment)
			f.tagged(k)
			f.keys = append(f.keys, k)
			return k, nil
		},
		EditPublicKey: func(_ context.Context, id client.PublicKeyId, comment, description string, expires time.Time, tags []string) (client.PublicKey, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			i := slices.IndexFunc(f.keys, func(k client.PublicKey) bool { return k.Id == id })
			k := &f.keys[i]
			k.Comment, k.Description, k.ExpiresAt, k.Tags = comment, description, expires, tags
			f.tagged(*k)
			return *k, nil
		},
		ChangeKeyTags: func(_ context.Context, ids []client.PublicKeyId, add, remove []string) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.record("change tags %v +%s -%s", ids, strings.Join(add, ","), strings.Join(remove, ","))
			return nil
		},
		ListTags: func(context.Context) ([]client.Tag, error) { return nil, nil },
		ListRules: func(context.Context, bool) ([]client.Rule, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return slices.Clone(f.rules), nil
		},
		ListKeyAccounts: func(context.Context, client.PublicKeyId, bool) ([]client.Account, error) { return nil, nil },
	}))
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

func TestEditHasNoAccountsField(t *testing.T) {
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "me@host"}},
		rules:    []client.Rule{{Id: 10, PublicKeyId: 1, AccountId: 1}},
	}
	h := startList(t, f)
	if s := screen(h); !strings.Contains(s, "1/1") {
		t.Fatalf("list misses the rule count:\n%s", s)
	}
	h.Press("e")
	if s := screen(h); strings.Contains(s, "linked") || strings.Contains(s, "All accounts") {
		t.Fatalf("the form edits only the key and its tags:\n%s", s)
	}
}

func TestEditShowsTheKeyDisabled(t *testing.T) {
	f := keyToShow()
	h := startList(t, f)
	h.Press("e")
	if s := screen(h); !strings.Contains(s, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5") || strings.Contains(s, "W591q a@host") {
		t.Fatalf("form misses the key:\n%s", s)
	}
	h.Type(" laptop") // the comment has the focus, not the key
	h.Press("ctrl+s")
	h.Settle()
	if k := f.keys[0]; k.Comment != "a@host laptop" || k.Data != "AAAAC3NzaC1lZDI1NTE5AAAAILtcZySCsNzKkaIaTtY7Fa/eiqE3jacs0Bs0lYnW591q" {
		t.Fatalf("saved %+v", k)
	}
}
