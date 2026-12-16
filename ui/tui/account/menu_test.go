// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

func threeAccounts() *fake {
	return &fake{accounts: []client.Account{
		{Id: 1, Username: "root", Host: "alpha", Port: 22, Connector: "ssh", IsActive: true},
		{Id: 2, Username: "root", Host: "beta", Port: 22, Connector: "ssh", IsActive: true},
		{Id: 3, Username: "root", Host: "gamma", Port: 22, Connector: "ssh"},
	}}
}

func TestMenuDeactivatesCheckedActiveAccounts(t *testing.T) {
	f := threeAccounts()
	h := start(t, f)
	h.Press("ctrl+a")
	h.Press("m")
	s := screen(h)
	if !strings.Contains(s, "Deactivate") || strings.Contains(s, "Transfer") {
		t.Fatalf("menu for several accounts should offer deactivate, not transfer:\n%s", s)
	}
	h.Press("6") // deactivate
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"active 1 false", "active 2 false"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestRotateAsksForKeyType(t *testing.T) {
	f := threeAccounts()
	h := start(t, f)
	h.Press("m")
	h.Press("4") // rotate
	if s := screen(h); !strings.Contains(s, "Same type as now") || !strings.Contains(s, "mldsa44-ed25519") {
		t.Fatalf("key types missing:\n%s", s)
	}
	h.Press("down")
	h.Press("enter") // ed25519
	await(h, "All 1 accounts succeeded")
	if got := f.calls(); !slices.Equal(got, []string{`rotate 1 "ed25519"`}) {
		t.Fatalf("calls %v", got)
	}
}

// The host test asks before it runs and shows what it found.
func TestProbeAsksAndShowsTheResult(t *testing.T) {
	f := threeAccounts()
	f.hostInfo = []client.HostInfo{{Label: i18n.RawText("Key types refused"), Value: i18n.RawText("mldsa44-ed25519")}}
	h := start(t, f)
	h.Press("m")
	s := screen(h)
	entry := regexp.MustCompile(`(\d)\D{0,3}Test host`).FindStringSubmatch(s)
	if entry == nil {
		t.Fatalf("no numbered host test in the menu:\n%s", s)
	}
	h.Press(entry[1])
	await(h, "Fail2ban may block you.")
	h.Press("enter")
	await(h, "All 1 accounts succeeded")
	h.Press("esc")
	await(h, "Key types refused: mldsa44-ed25519")
	if got := f.calls(); !slices.Equal(got, []string{"probe 1"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestDecommissionManyOffersDeleteAnywayForFailed(t *testing.T) {
	f := threeAccounts()
	f.failFor = map[client.AccountId]bool{2: true}
	h := start(t, f)
	h.Press("ctrl+a")
	h.Press("delete")
	if s := screen(h); !strings.Contains(s, "Delete 3 accounts?") {
		t.Fatalf("no confirmation:\n%s", s)
	}
	h.Press("right")
	h.Press("enter") // remove from hosts and delete
	await(h, "1 of 3 accounts failed")
	h.Press("esc")
	await(h, "removed from 1 of the hosts")
	h.Press("right")
	h.Press("enter") // delete anyway
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"decommission", "decommission", "decommission", "delete [2]"}) {
		t.Fatalf("calls %v", got)
	}
}

// Changing tags adds and removes them on every checked account in one go and
// writes only the accounts whose tags change.
func TestMenuChangesTagsOfCheckedAccounts(t *testing.T) {
	f := threeAccounts()
	f.accounts[0].Tags = []string{"old"}
	f.accounts[1].Tags = []string{"env:prod"}
	h := start(t, f)
	h.Press("ctrl+a")
	h.Press("m")
	entry := regexp.MustCompile(`(\d)\D{0,3}Change tags`).FindStringSubmatch(screen(h))
	if entry == nil {
		t.Fatalf("no numbered tag change in the menu:\n%s", screen(h))
	}
	h.Press(entry[1])
	await(h, "Remove tags")
	if s := screen(h); !strings.Contains(s, "Apply") || strings.Contains(s, "Reset") {
		t.Fatalf("tag change should be a popup with cancel and apply:\n%s", s)
	}
	h.Type("env:prod")
	h.Press("enter")
	h.Press("enter") // empty: on to remove
	h.Type("old")
	h.Press("enter")
	h.Press("ctrl+s")
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"tags env:prod", "tags env:prod"}) {
		t.Fatalf("calls %v", got)
	}
}

// Change tags keeps its number in the menu; esc drops the entered tags without
// asking and keeps the selection.
func TestChangeTagsEscDiscards(t *testing.T) {
	f := threeAccounts()
	h := start(t, f)
	h.Press("ctrl+a")
	h.Press("m")
	h.Press("3") // change tags, as in the key list
	await(h, "Remove tags")
	h.Type("env:prod")
	h.Press("enter")
	h.Press("esc")
	h.Settle()
	if s := screen(h); strings.Contains(s, "Remove tags") || strings.Contains(s, "unsaved changes") || len(f.calls()) != 0 {
		t.Fatalf("esc should close the popup without asking or changes, calls %v:\n%s", f.calls(), s)
	}
	if s := screen(h); !strings.Contains(s, "3 selected") {
		t.Fatalf("esc should keep the checked accounts:\n%s", s)
	}
}
