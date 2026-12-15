// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
)

func TestDeployRunsOnReachedActiveAccounts(t *testing.T) {
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "a@host"}},
		rules:    []client.Rule{{Id: 10, PublicKeyId: 1, AccountId: 1}, {Id: 11, PublicKeyId: 1, AccountId: 2}},
	}
	f.accounts[0].IsActive = false
	h := startList(t, f)
	h.Press("m")
	h.Press("1") // deploy
	h.Await(func() bool { return strings.Contains(screen(h), "Deploying Accounts") })
	h.Settle()
	if !slices.Equal(f.log, []string{"deploy [2]"}) {
		t.Fatalf("calls %v", f.log)
	}
}

func TestDeployWithoutAccountsSaysSo(t *testing.T) {
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "a@host"}},
	}
	h := startList(t, f)
	h.Press("m")
	h.Press("1")
	if s := screen(h); !strings.Contains(s, "a@host reaches no account") {
		t.Fatalf("no message:\n%s", s)
	}
}

func TestMenuAddsTagToCheckedKeys(t *testing.T) {
	f := &fake{
		accounts: someAccounts(),
		keys: []client.PublicKey{
			{Id: 1, Algorithm: "ssh-ed25519", Comment: "a@host"},
			{Id: 2, Algorithm: "ssh-ed25519", Comment: "b@host", Tags: []string{"ci"}},
		},
	}
	h := startList(t, f)
	h.Press("ctrl+a")
	h.Press("m")
	h.Press("3") // deploy, verify, change tags
	h.Await(func() bool { return strings.Contains(screen(h), "Add tags") })
	h.Type("team:ops")
	h.Press("enter")
	h.Press("ctrl+s")
	h.Settle()
	if !slices.Equal(f.log, []string{"tags 1 team:ops", "tags 2 ci,team:ops"}) {
		t.Fatalf("calls %v", f.log)
	}
}

const shownKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILtcZySCsNzKkaIaTtY7Fa/eiqE3jacs0Bs0lYnW591q a@host"

func keyToShow() *fake {
	return &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAILtcZySCsNzKkaIaTtY7Fa/eiqE3jacs0Bs0lYnW591q", Comment: "a@host"}},
	}
}

func TestShowKeyWithoutClipboard(t *testing.T) {
	h := startList(t, keyToShow())
	h.Press("m")
	h.Press("4") // deploy, verify, change tags, show
	if s := screen(h); !strings.Contains(s, shownKey) || strings.Contains(s, "Copy") {
		t.Fatalf("key not shown or copy offered:\n%s", s)
	}
	h.Press("enter")
	if h.App.Layers() != 0 {
		t.Fatal("ok did not close")
	}
}

func TestShowCheckedKeysWrapsAndScrolls(t *testing.T) {
	f := keyToShow()
	long := strings.Repeat("A", 300)
	f.keys = append(f.keys, client.PublicKey{Id: 2, Algorithm: "ssh-rsa", Data: long, Comment: "b@host"})
	h := startList(t, f)
	h.Send(tea.WindowSizeMsg{Width: 80, Height: 12})
	h.Settle()
	h.Press("ctrl+a")
	h.Press("m")
	h.Press("4")
	s := screen(h)
	if !strings.Contains(s, "a@host") || strings.Contains(s, "b@host") {
		t.Fatalf("expected the first key, the second cut off:\n%s", s)
	}
	for range 10 {
		h.Press("down")
	}
	if s := screen(h); !strings.Contains(s, "b@host") || strings.Contains(s, "a@host") {
		t.Fatalf("scrolling did not reach the second key:\n%s", s)
	}
}
