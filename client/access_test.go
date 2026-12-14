// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestExpired(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		at   time.Time
		want bool
	}{
		{time.Time{}, false},
		{now.Add(time.Second), false},
		{now, true},
		{now.Add(-time.Second), true},
	} {
		if got := Expired(tc.at, now); got != tc.want {
			t.Errorf("Expired(%v) = %v", tc.at, got)
		}
	}
}

// describe renders the access of one account compactly:
// "key@expiry[*]<-sources", * marking an all-accounts rule.
func describe(access []Access) []string {
	out := make([]string, len(access))
	for i, a := range access {
		until := "never"
		if !a.ExpiresAt.IsZero() {
			until = a.ExpiresAt.Format("02")
		}
		all := ""
		if a.AllAccounts {
			all = "*"
		}
		via := ""
		for _, v := range a.Via {
			via += fmt.Sprintf(" r%d", v.Rule)
		}
		out[i] = fmt.Sprintf("%d@%s%s<-%s", a.PublicKey.Id, until, all, via[1:])
	}
	return out
}

func TestResolveAccess(t *testing.T) {
	now := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	day := func(d int) time.Time { return time.Date(2026, 6, d, 0, 0, 0, 0, time.UTC) }
	data := AccessData{
		Keys: []PublicKey{
			{Id: 1, Tags: []string{"mine", "nitrokey"}},
			{Id: 2, Tags: []string{"mine"}, ExpiresAt: day(20)},
			{Id: 3, Tags: []string{"mine"}, ExpiresAt: day(5)}, // expired
			{Id: 4},
			{Id: 5, Tags: []string{"ansible"}},
		},
		Rules: []Rule{
			{Id: 1, PublicKeyId: 4, AccountId: 10, ExpiresAt: day(15)},
			{Id: 2, PublicKeyId: 2, AccountId: 10},
			{Id: 4, PublicKeyId: 4, AccountId: 11, ExpiresAt: day(1)}, // expired
			{Id: 5, PublicKeyId: 99, AccountId: 12},                   // unknown key
			{Id: 7, PublicKeyTag: "mine", AccountTag: "os:debian", ExpiresAt: day(25)},
			{Id: 3, PublicKeyId: 4},                                               // all accounts
			{Id: 9, PublicKeyId: 5, AccountTag: "site:berlin", ExpiresAt: day(2)}, // expired
			{Id: 8, PublicKeyTag: "nitrokey", AccountId: 12},
			{Id: 6, PublicKeyTag: "nobody", AccountTag: "os:debian"},
		},
	}
	accounts := []Account{
		{Id: 10, Tags: []string{"os:debian", "site:berlin"}},
		{Id: 11, Tags: []string{"os:debian"}},
		{Id: 12},
		{Id: 13},
	}

	got := ResolveAccess(data, accounts, now, false)
	want := map[AccountId][]string{
		// key 4: rule 1 ends on the 15th, the all-accounts rule never: never wins
		// key 2: rule 2 never, rule 7 until the 25th, but the key itself ends on the 20th
		10: {"1@25<-r7", "2@20<-r2 r7", "4@never*<-r1 r3"},
		11: {"1@25<-r7", "2@20<-r7", "4@never*<-r3"},
		12: {"1@never<-r8", "4@never*<-r3"},
		13: {"4@never*<-r3"},
	}
	for _, a := range accounts {
		if d := describe(got[a.Id]); !slices.Equal(d, want[a.Id]) {
			t.Errorf("account %d: %q, want %q", a.Id, d, want[a.Id])
		}
	}

	got = ResolveAccess(data, accounts, now, true)
	want = map[AccountId][]string{
		10: {"1@25<-r7", "2@20<-r2 r7", "3@05<-r7", "4@never*<-r1 r3", "5@02<-r9"},
		11: {"1@25<-r7", "2@20<-r7", "3@05<-r7", "4@never*<-r3 r4"},
		12: {"1@never<-r8", "4@never*<-r3"},
		13: {"4@never*<-r3"},
	}
	for _, a := range accounts {
		if d := describe(got[a.Id]); !slices.Equal(d, want[a.Id]) {
			t.Errorf("expired, account %d: %q, want %q", a.Id, d, want[a.Id])
		}
	}

	if got := ResolveAccess(data, accounts[1:2], now, false); len(got) != 1 || len(got[10]) != 0 {
		t.Errorf("only the asked accounts are resolved: %v", got)
	}
	if got := ResolveAccess(AccessData{}, []Account{{Id: 1}}, now, false); got[1] == nil || len(got[1]) != 0 {
		t.Errorf("an account without keys gets an empty list: %#v", got)
	}
}

func TestResolveAccessAllKeys(t *testing.T) {
	now := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	data := AccessData{
		Keys: []PublicKey{{Id: 1}, {Id: 2, ExpiresAt: now.Add(-time.Hour)}, {Id: 3}},
		Rules: []Rule{
			{Id: 1, AccountTag: "admin"},
			{Id: 2, AccountId: 20, ExpiresAt: now.Add(time.Hour)},
		},
	}
	accounts := []Account{{Id: 10, Tags: []string{"admin"}}, {Id: 20}, {Id: 30}}
	got := ResolveAccess(data, accounts, now, false)
	want := map[AccountId][]string{
		10: {"1@never<-r1", "3@never<-r1"},
		20: {"1@10<-r2", "3@10<-r2"},
		30: {},
	}
	for _, a := range accounts {
		if d := describe(got[a.Id]); !slices.Equal(d, want[a.Id]) {
			t.Errorf("account %d: %q, want %q", a.Id, d, want[a.Id])
		}
	}
}
