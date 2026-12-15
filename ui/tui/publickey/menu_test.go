// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"errors"
	"slices"
	"strings"
	"testing"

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

func TestShowKeyCopiesTheLine(t *testing.T) {
	f := keyToShow()
	h := startList(t, f)
	h.Press("m")
	h.Press("4") // deploy, verify, change tags, show
	if s := screen(h); !strings.Contains(s, shownKey) || !strings.Contains(s, "Copy key") {
		t.Fatalf("key not shown:\n%s", s)
	}
	h.Press("enter") // copy has the focus
	h.Settle()
	if !slices.Equal(f.copied, []string{shownKey}) {
		t.Fatalf("copied %q", f.copied)
	}
	if s := screen(h); !strings.Contains(s, "Key copied to clipboard.") {
		t.Fatalf("no confirmation:\n%s", s)
	}
}

func TestShowKeyReportsCopyError(t *testing.T) {
	f := keyToShow()
	f.copyErr = errors.New("no clipboard")
	h := startList(t, f)
	h.Press("m")
	h.Press("4")
	h.Press("enter")
	h.Settle()
	if s := screen(h); !strings.Contains(s, "Could not copy the key: no clipboard") {
		t.Fatalf("no error:\n%s", s)
	}
}
