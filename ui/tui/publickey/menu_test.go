// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

func TestMenuMakesCheckedKeysGlobal(t *testing.T) {
	f := &fake{
		accounts: someAccounts(),
		keys: []client.PublicKey{
			{Id: 1, Algorithm: "ssh-ed25519", Comment: "a@host"},
			{Id: 2, Algorithm: "ssh-ed25519", Comment: "b@host", AllAccounts: true},
			{Id: 3, Algorithm: "ssh-ed25519", Comment: "c@host"},
		},
	}
	h := startList(t, f)
	h.Press("ctrl+a")
	h.Press("m")
	h.Press("1") // make global
	h.Settle()
	for _, k := range f.keys {
		if !k.AllAccounts || k.Comment == "" {
			t.Fatalf("keys %+v", f.keys)
		}
	}
}

func TestDeployRunsOnLinkedActiveAccounts(t *testing.T) {
	f := &fake{
		accounts: someAccounts(),
		keys:     []client.PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Comment: "a@host"}},
		links:    []client.Link{{1, 1, time.Time{}}, {2, 1, time.Time{}}},
	}
	f.accounts[0].IsActive = false
	h := startList(t, f)
	h.Press("m")
	h.Press("3") // deploy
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
	h.Press("3")
	if s := screen(h); !strings.Contains(s, "a@host reaches no account") {
		t.Fatalf("no message:\n%s", s)
	}
}
