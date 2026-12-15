// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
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
