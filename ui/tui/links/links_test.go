// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package links_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/account"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/publickey"
)

// fake logs the rule changes; err refuses them.
type fake struct {
	rules []client.Rule
	log   []string
	err   error
}

func (f *fake) client() client.Client {
	pks := []client.PublicKey{
		{Id: 1, Algorithm: "ssh-ed25519", Comment: "alice@laptop"},
		{Id: 2, Algorithm: "ssh-ed25519", Comment: "ansible@ci"},
	}
	accounts := []client.Account{
		{Id: 1, Username: "root", Host: "alpha", Port: 22, IsActive: true},
		{Id: 2, Username: "root", Host: "beta", Port: 22, IsActive: true, Tags: []string{"os:debian"}},
		{Id: 3, Username: "root", Host: "gamma", Port: 22},
	}
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts:      func(context.Context) ([]client.Account, error) { return accounts, nil },
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return nil, nil },
		GetAccount:        func(_ context.Context, id client.AccountId) (client.Account, error) { return accounts[id-1], nil },
		ListPublicKeys:    func(context.Context) ([]client.PublicKey, error) { return pks, nil },
		GetPublicKey:      func(_ context.Context, id client.PublicKeyId) (client.PublicKey, error) { return pks[id-1], nil },
		ListConnectorKeys: func(context.Context) ([]string, error) { return nil, nil },
		ListTags:          func(context.Context) ([]client.Tag, error) { return nil, nil },
		ListRules:         func(context.Context, bool) ([]client.Rule, error) { return f.rules, nil },
		ChangeRules: func(_ context.Context, create []client.Rule, remove []client.RuleId) error {
			var pairs []string
			for _, r := range create {
				pairs = append(pairs, fmt.Sprintf("%d>%d", r.PublicKeyId, r.AccountId))
			}
			f.log = append(f.log, fmt.Sprintf("create %v delete %v", pairs, remove))
			return f.err
		},
		DeleteRules: func(_ context.Context, ids ...client.RuleId) error {
			f.log = append(f.log, fmt.Sprintf("delete %v", ids))
			return f.err
		},
	}))
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func start(t *testing.T, page kit.Component) (*kittest.Harness, *layout.Router) {
	t.Helper()
	i18n.SetLang("en")
	r := layout.NewRouter(page)
	h := kittest.New(t, r)
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 30})
	h.Settle()
	h.Press("l")
	h.Await(func() bool { return r.Depth() == 2 })
	return h, r
}

func (f *fake) expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.log, want) {
		t.Fatalf("calls %q, want %q", f.log, want)
	}
}

func TestAKeyIsGivenToSeveralAccounts(t *testing.T) {
	f := &fake{}
	h, r := start(t, publickey.New(f.client()))
	if s := screen(h); !strings.Contains(s, "Accounts for ") || !strings.Contains(s, "account inactive") {
		t.Fatalf("page:\n%s", s)
	}
	h.Press("space")
	h.Press("down")
	h.Press("space")
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "create [1>1 1>2] delete []")
}

func TestAnAccountGetsAndLosesKeysAtOnce(t *testing.T) {
	f := &fake{rules: []client.Rule{{Id: 7, PublicKeyId: 2, AccountId: 1}}}
	h, r := start(t, account.New(f.client()))
	h.Press("space") // ansible, linked and so first
	h.Press("down")
	h.Press("space")
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "create [1>1] delete [7]")
}

func TestOnlyTakingAwayDeletes(t *testing.T) {
	f := &fake{rules: []client.Rule{{Id: 7, PublicKeyId: 1, AccountId: 1}}}
	h, r := start(t, publickey.New(f.client()))
	h.Press("space")
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "delete [7]")
}

func TestAccessByATagStays(t *testing.T) {
	f := &fake{rules: []client.Rule{{Id: 7, PublicKeyId: 1, AccountTag: "os:debian"}}}
	h, r := start(t, publickey.New(f.client()))
	if s := screen(h); !strings.Contains(s, "via os:debian (rule 7)") {
		t.Fatalf("reason missing:\n%s", s)
	}
	h.Press("space") // beta, reached by its tag and so first
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t)

	h.Press("l")
	h.Await(func() bool { return r.Depth() == 2 })
	h.Press("ctrl+a")
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "create [1>1 1>3] delete []")
}

func TestAnExpiredLinkIsRenewed(t *testing.T) {
	f := &fake{rules: []client.Rule{{Id: 7, PublicKeyId: 1, AccountId: 1, ExpiresAt: time.Now().Add(-time.Hour)}}}
	h, r := start(t, publickey.New(f.client()))
	if s := screen(h); !strings.Contains(s, "expired 20") {
		t.Fatalf("expiry missing:\n%s", s)
	}
	h.Press("space")
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "create [1>1] delete [7]")
}

func TestSearchKeepsHiddenChanges(t *testing.T) {
	f := &fake{}
	h, r := start(t, publickey.New(f.client()))
	h.Press("space") // alpha
	h.Press("/")
	h.Type("beta")
	h.Press("enter")
	if s := screen(h); strings.Contains(s, "alpha") {
		t.Fatalf("search does not filter:\n%s", s)
	}
	h.Press("space")
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "create [1>1 1>2] delete []")
}

// filter adds the filter at place kind of the popup, with its option.
func filter(h *kittest.Harness, kind, option int) {
	clickOn(h, "Filter")
	for range kind {
		h.Press("down")
	}
	h.Press("enter")
	for range option {
		h.Press("down")
	}
	h.Press("enter")
}

// clickOn clicks the last place showing text.
func clickOn(h *kittest.Harness, text string) {
	h.T.Helper()
	at, line := -1, 0
	for y, l := range strings.Split(screen(h), "\n") {
		if before, _, ok := strings.Cut(l, text); ok {
			at, line = ansi.StringWidth(before), y
		}
	}
	if at < 0 {
		h.T.Fatalf("no %q:\n%s", text, screen(h))
	}
	h.Click(at+1, line)
}

func TestFilterByTagAndCheckAll(t *testing.T) {
	f := &fake{}
	h, r := start(t, publickey.New(f.client()))
	filter(h, 0, 0)
	if s := screen(h); !strings.Contains(s, "Tag: os:debian") || !strings.Contains(s, "root@beta") || strings.Contains(s, "root@alpha") {
		t.Fatalf("not filtered by tag:\n%s", s)
	}
	clickOn(h, "root@beta")
	h.Press("ctrl+a") // off
	h.Press("ctrl+a") // on, the shown one only
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "create [1>2] delete []")
}

func TestFilterByAccessKeepsToggledRows(t *testing.T) {
	f := &fake{rules: []client.Rule{{Id: 7, PublicKeyId: 1, AccountId: 1}}}
	h, r := start(t, publickey.New(f.client()))
	filter(h, 1, 0)
	if s := screen(h); !strings.Contains(s, "root@alpha") || strings.Contains(s, "root@beta") {
		t.Fatalf("not filtered by access:\n%s", s)
	}
	clickOn(h, "root@alpha")
	if s := screen(h); !strings.Contains(s, "root@alpha") {
		t.Fatalf("the row went away when toggled:\n%s", s)
	}
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "delete [7]")
}

func TestFilterInactiveAccounts(t *testing.T) {
	h, _ := start(t, publickey.New((&fake{}).client()))
	filter(h, 2, 0)
	if s := screen(h); !strings.Contains(s, "root@gamma") || strings.Contains(s, "root@alpha") {
		t.Fatalf("not filtered by inactive:\n%s", s)
	}
}

func TestGroupByTagChecksAGroup(t *testing.T) {
	f := &fake{}
	h, r := start(t, publickey.New(f.client()))
	clickOn(h, "View")
	h.Press("right")
	h.Press("ctrl+s")
	s := screen(h)
	if !strings.Contains(s, "Untagged") || !strings.Contains(s, "os:debian") {
		t.Fatalf("not grouped by tag:\n%s", s)
	}
	h.Send(tea.WindowSizeMsg{Width: 64, Height: 20})
	h.Settle()
	clickOn(h, "Untagged")
	h.Press("space")
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "create [1>1 1>3] delete []")
}

func TestLeavingAsksOnlyWithChanges(t *testing.T) {
	f := &fake{}
	h, r := start(t, publickey.New(f.client()))
	h.Press("esc")
	if r.Depth() != 1 {
		t.Fatal("esc did not leave the unchanged page")
	}
	h.Press("l")
	h.Await(func() bool { return r.Depth() == 2 })
	h.Press("space")
	h.Press("esc")
	if r.Depth() != 2 || h.App.Layers() != 1 {
		t.Fatalf("no question before discarding:\n%s", screen(h))
	}
	f.expect(t)
}

func TestAFailedSaveKeepsThePage(t *testing.T) {
	f := &fake{err: errors.New("rule 7 not found")}
	h, r := start(t, publickey.New(f.client()))
	h.Press("space")
	h.Press("ctrl+s")
	h.Await(func() bool { return strings.Contains(screen(h), "rule 7 not found") })
	h.Press("esc")
	if r.Depth() != 2 || !r.Unsaved() {
		t.Fatal("the changes are gone")
	}
}

func TestEnterAndAClickOnTheNameToggle(t *testing.T) {
	f := &fake{}
	h, r := start(t, publickey.New(f.client()))
	h.Press("enter") // alpha
	for y, l := range strings.Split(screen(h), "\n") {
		if x := strings.Index(l, "root@beta"); x >= 0 {
			h.Click(x+2, y)
		}
	}
	h.Press("ctrl+s")
	h.Await(func() bool { return r.Depth() == 1 })
	f.expect(t, "create [1>1 1>2] delete []")
}

func TestAKeyForAllAccountsSaysWhyItIsFixed(t *testing.T) {
	f := &fake{rules: []client.Rule{{Id: 7, PublicKeyId: 1}}}
	h, _ := start(t, publickey.New(f.client()))
	before := h.View()
	h.Press("enter")
	s := screen(h)
	if strings.Count(s, "[x]") != 3 || !strings.Contains(s, "via all accounts (rule 7)") || !strings.Contains(s, "come from a wider rule") {
		t.Fatalf("no reason given:\n%s", s)
	}
	if h.View() == before {
		t.Fatal("trying to change a fixed row shows no reaction")
	}
}
