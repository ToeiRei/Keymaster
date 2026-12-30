// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package api

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestCheckImports(t *testing.T) {
	now := time.Now()
	found := []PublicKey{{Algorithm: "ssh-ed25519", Data: "A"}, {Algorithm: "ssh-ed25519", Data: "B"}, {Algorithm: "ssh-dss", Data: "C"}}
	keys := []PublicKey{{Id: 1, Algorithm: "ssh-ed25519", Data: "A", Tags: []string{"ops"}}}
	accounts := []Account{{Id: 1, Tags: []string{"lab"}}, {Id: 2, Tags: []string{"lab", "web"}}, {Id: 3}}
	known, fresh := ImportCheck{Known: true}, ImportCheck{}
	weak := ImportCheck{Weak: true}
	for name, c := range map[string]struct {
		rules []Rule
		want  []ImportCheck
	}{
		"no rule":                {nil, []ImportCheck{known, fresh, weak}},
		"rules for other keys":   {[]Rule{{PublicKeyId: 1}, {PublicKeyTag: "ops"}}, []ImportCheck{known, fresh, weak}},
		"an expired rule":        {[]Rule{{ExpiresAt: now.Add(-time.Hour)}}, []ImportCheck{known, fresh, weak}},
		"all keys to a tag":      {[]Rule{{AccountTag: "lab"}, {AccountTag: "web"}}, []ImportCheck{known, {Spreads: true, Reaches: 2}, {Weak: true, Spreads: true, Reaches: 2}}},
		"all keys to nobody yet": {[]Rule{{AccountTag: "later"}}, []ImportCheck{known, {Spreads: true}, {Weak: true, Spreads: true}}},
	} {
		if got := CheckImports(found, AccessData{keys, c.rules}, accounts, now); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestShortComment(t *testing.T) {
	if got := ShortComment("alice"); got != "alice" {
		t.Errorf("got %q", got)
	}
	for _, long := range []string{strings.Repeat("a", 5000), strings.Repeat("ü", 5000), "x" + strings.Repeat("ü", 5000)} {
		got := ShortComment(long)
		if len(got) > MaxCommentLength || len(got) < MaxCommentLength-4 || !utf8.ValidString(got) || !strings.HasSuffix(got, "...") {
			t.Errorf("cut to %d bytes: %q", len(got), got)
		}
	}
}
