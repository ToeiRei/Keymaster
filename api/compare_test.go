// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that the comparison of a host tells what a deploy changes
// and why.

package api

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCompareTellsWhatADeployDoesAndWhy(t *testing.T) {
	soon := time.Date(2027, 1, 4, 23, 59, 0, 0, time.UTC)
	key := func(name string) HostKey {
		return HostKey{Algorithm: "ssh-ed25519", Data: name, Comment: name}
	}
	with := func(k HostKey, change func(*HostKey)) HostKey {
		change(&k)
		return k
	}
	until := func(k *HostKey) { k.ExpiresAt = soon }
	system := func(k *HostKey) { k.System = true }
	var keys []PublicKey
	for i, name := range []string{"same", "new", "shorter", "renamed", "limited", "revoked", "expired"} {
		keys = append(keys, PublicKey{Id: PublicKeyId(i + 1), Algorithm: "ssh-ed25519", Data: name, Comment: name})
	}
	rule := []AccessSource{{Rule: 9}}

	d := Compare(7, Comparison{
		Held: []HostKey{
			key("same"), key("same"), key("shorter"), key("revoked"), key("expired"), key("stranger"),
			with(key("renamed"), func(k *HostKey) { k.Comment = "old name" }),
			with(key("limited"), func(k *HostKey) { k.Options = "no-pty" }),
			with(key("old system"), system),
		},
		Wanted: []HostKey{
			key("same"), key("new"), with(key("shorter"), until), key("renamed"), key("limited"), with(key("system"), system),
		},
	}, CompareData{
		Access:  []Access{{PublicKey: keys[1], Via: rule}},
		Expired: []Access{{PublicKey: keys[1], Via: rule}, {PublicKey: keys[6]}},
		Keys:    keys,
	})

	want := map[string]struct {
		change Change
		reason ChangeReason
		known  bool
	}{
		"same":       {Unchanged, ReasonNone, true},
		"new":        {Added, ReasonRule, true},
		"shorter":    {Changed, ReasonExpiry, true},
		"renamed":    {Changed, ReasonText, true},
		"limited":    {Changed, ReasonText, true},
		"revoked":    {Removed, ReasonNoRule, true},
		"expired":    {Removed, ReasonExpired, true},
		"stranger":   {Removed, ReasonUnknown, false},
		"system":     {Added, ReasonSystem, false},
		"old system": {Removed, ReasonSystem, false},
	}
	if d.Account != 7 || !d.Detailed || len(d.Keys) != len(want) {
		t.Fatalf("difference = %+v", d)
	}
	for _, k := range d.Keys {
		w := want[k.Comment]
		if k.Change != w.change || k.Reason != w.reason || (k.PublicKey != 0) != w.known {
			t.Errorf("%s: change %d, reason %d, key %d; want %+v", k.Comment, k.Change, k.Reason, k.PublicKey, w)
		}
		if k.Comment == "new" && !slices.Equal(k.Via, rule) {
			t.Errorf("new comes via %v", k.Via)
		}
		if k.Comment == "shorter" && (!k.HostExpiresAt.IsZero() || !k.ExpiresAt.Equal(soon)) {
			t.Errorf("shorter goes from %v to %v", k.HostExpiresAt, k.ExpiresAt)
		}
	}
	if got := len(d.Changed()); got != len(want)-1 {
		t.Errorf("%d changed", got)
	}
}

// Of two lines for one key on the host, the one that differs is reported.
func TestCompareFindsTheOddLineOfADoubledKey(t *testing.T) {
	k := HostKey{Algorithm: "a", Data: "d", Comment: "c"}
	odd := k
	odd.ExpiresAt = time.Unix(1, 0)
	d := Compare(1, Comparison{Held: []HostKey{k, odd}, Wanted: []HostKey{k}}, CompareData{})
	if len(d.Keys) != 1 || d.Keys[0].Reason != ReasonExpiry {
		t.Fatalf("keys = %+v", d.Keys)
	}
}

// The same key stored twice, with a comment each, is on the host twice too.
func TestCompareADoubledKeyOfKeymaster(t *testing.T) {
	old, renamed := HostKey{Algorithm: "a", Data: "d", Comment: "old"}, HostKey{Algorithm: "a", Data: "d", Comment: "new"}
	stored := []PublicKey{{Id: 1, Algorithm: "a", Data: "d", Comment: "old"}, {Id: 2, Algorithm: "a", Data: "d", Comment: "new"}}
	access := []Access{{PublicKey: stored[0]}, {PublicKey: stored[1]}}
	both := []HostKey{old, renamed}
	for name, c := range map[string]struct {
		held, wanted []HostKey
		change       Change
		key          PublicKeyId
	}{
		"both are there":     {both, both, Unchanged, 1},
		"in another order":   {[]HostKey{renamed, old}, both, Unchanged, 1},
		"one is missing":     {[]HostKey{old}, both, Changed, 2},
		"one is too many":    {both, []HostKey{old}, Changed, 1},
		"only the other one": {[]HostKey{renamed}, []HostKey{renamed}, Unchanged, 2},
	} {
		d := Compare(1, Comparison{Held: c.held, Wanted: c.wanted}, CompareData{Access: access, Keys: stored})
		if len(d.Keys) != 1 || d.Keys[0].Change != c.change || d.Keys[0].PublicKey != c.key {
			t.Errorf("%s: %+v", name, d.Keys)
		}
	}
}

func TestCompareLines(t *testing.T) {
	render := func(lines []LineDifference) string {
		var b strings.Builder
		for _, l := range lines {
			b.WriteString(map[Change]string{Unchanged: " ", Added: "+", Removed: "-"}[l.Change] + l.Text + "|")
		}
		return b.String()
	}
	for name, tc := range map[string]struct{ old, new, want string }{
		"equal but for blanks": {"a \r\nb\n\n", "a\nb", " a| b|"},
		"no file yet":          {"", "a\nb\n", "+a|+b|"},
		"emptied":              {"a\nb", "", "-a|-b|"},
		"both empty":           {"", "", ""},
		"replaced":             {"a\nb\nc", "a\nx\nc", " a|-b|+x| c|"},
		"moved":                {"a\nb\nc", "b\nc\na", "-a| b| c|+a|"},
		"disguised":            {"a\u202eb\x1b[2Jc\td", "", "-a\ufffdb\ufffd[2Jc d|"},
	} {
		if got := render(compareLines(tc.old, tc.new)); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	big := strings.Repeat("a\n", 3000)
	if got := len(compareLines(big+"x", strings.Repeat("b\n", 3000)+"x")); got != 6001 {
		t.Errorf("large files: %d lines", got)
	}
}
