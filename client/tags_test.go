// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"slices"
	"strings"
	"testing"
)

func TestNormalizeTag(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"debian", "debian"},
		{"  OS:Debian ", "os:debian"},
		{"site/berlin-1", "site/berlin-1"},
		{"0day", "0day"},
		{"a.b_c", "a.b_c"},
		{strings.Repeat("x", MaxTagLength), strings.Repeat("x", MaxTagLength)},
	} {
		if got, err := NormalizeTag(tc.in); err != nil || got != tc.want {
			t.Errorf("NormalizeTag(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{"", "   ", ":debian", "-x", "two words", "debiän", "a,b", strings.Repeat("x", MaxTagLength+1)} {
		if got, err := NormalizeTag(in); err == nil {
			t.Errorf("NormalizeTag(%q) = %q, want an error", in, got)
		}
	}
}

func TestNormalizeTags(t *testing.T) {
	got, err := NormalizeTags([]string{"b", "A", " a ", "b"})
	if err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("NormalizeTags = %q, %v", got, err)
	}
	if got, err := NormalizeTags(nil); err != nil || len(got) != 0 {
		t.Fatalf("NormalizeTags(nil) = %q, %v", got, err)
	}
	if _, err := NormalizeTags([]string{"ok", "not ok"}); err == nil {
		t.Fatal("an invalid tag must fail the whole set")
	}
}

func TestHasTags(t *testing.T) {
	have := []string{"os:debian", "site:berlin"}
	for _, tc := range []struct {
		want []string
		ok   bool
	}{
		{nil, true},
		{[]string{"os:debian"}, true},
		{[]string{"os:debian", "site:berlin"}, true},
		{[]string{"os:debian", "site:paris"}, false},
		{[]string{"os"}, false},
	} {
		if got := HasTags(have, tc.want); got != tc.ok {
			t.Errorf("HasTags(%q, %q) = %v", have, tc.want, got)
		}
	}
}

func TestParseTagColor(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{" Red ", "red"},
		{"magenta", "magenta"},
		{"#ABC", "#aabbcc"},
		{"#12ab9F", "#12ab9f"},
	} {
		if got, err := ParseTagColor(tc.in); err != nil || got != tc.want {
			t.Errorf("ParseTagColor(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{"purple", "#12", "#1234", "#12345g", "123456", "#"} {
		if got, err := ParseTagColor(in); err == nil {
			t.Errorf("ParseTagColor(%q) = %q, want an error", in, got)
		}
	}
}

// TestTagColor pins the calculated colors: changing the hash or the palette
// would recolor every tag users already know.
func TestTagColor(t *testing.T) {
	for name, want := range map[string]string{
		"debian":      "blue",
		"mine":        "cyan",
		"nitrokey":    "orange",
		"os:debian":   "orange",
		"site:berlin": "red",
	} {
		if got := TagColor(name, ""); got != want {
			t.Errorf("TagColor(%q) = %q, want %q", name, got, want)
		}
	}
	if got := TagColor("os:debian", "#102030"); got != "#102030" {
		t.Errorf("an override must win: %q", got)
	}
}
func TestRuleNormalize(t *testing.T) {
	ok := []Rule{
		{PublicKeyId: 1},
		{PublicKeyTag: "Mine", AccountTag: "OS:Debian"},
		{PublicKeyTag: "mine", AccountId: 2},
		{PublicKeyId: 1, AccountTag: "x"},
		{PublicKeyId: 1, AccountId: 2},
		{AccountTag: "Admin"},
		{AccountId: 2},
	}
	for _, r := range ok {
		got, err := r.Normalize()
		if err != nil {
			t.Errorf("%+v: %v", r, err)
		}
		if got.PublicKeyTag != strings.ToLower(r.PublicKeyTag) || got.AccountTag != strings.ToLower(r.AccountTag) {
			t.Errorf("%+v: tags not normalized: %+v", r, got)
		}
	}
	bad := []Rule{
		{}, // all keys for all accounts
		{PublicKeyId: 1, PublicKeyTag: "x"},
		{PublicKeyTag: "x", AccountId: 2, AccountTag: "y"},
		{PublicKeyTag: "not ok"},
		{PublicKeyTag: "x", AccountTag: "not ok"},
	}
	for _, r := range bad {
		if _, err := r.Normalize(); err == nil {
			t.Errorf("%+v should be rejected", r)
		}
	}
	if !(Rule{PublicKeyId: 1}).AllAccounts() || (Rule{PublicKeyId: 1, AccountTag: "x"}).AllAccounts() {
		t.Error("AllAccounts")
	}
	if !(Rule{AccountId: 2}).AllKeys() || (Rule{PublicKeyTag: "a"}).AllKeys() {
		t.Error("AllKeys")
	}
	if !(Rule{Id: 1, PublicKeyTag: "a"}).SameTarget(Rule{Id: 2, PublicKeyTag: "a"}) || (Rule{PublicKeyTag: "a"}).SameTarget(Rule{PublicKeyTag: "a", AccountTag: "b"}) {
		t.Error("SameTarget")
	}
}

func TestRuleMatches(t *testing.T) {
	k := PublicKey{Id: 3, Tags: []string{"mine"}}
	for _, c := range []struct {
		rule Rule
		want bool
	}{
		{Rule{PublicKeyId: 3}, true},
		{Rule{PublicKeyId: 4}, false},
		{Rule{PublicKeyTag: "mine"}, true},
		{Rule{PublicKeyTag: "other"}, false},
		{Rule{AccountId: 7}, true}, // all keys
	} {
		if got := c.rule.MatchesKey(k); got != c.want {
			t.Errorf("%+v.MatchesKey = %v", c.rule, got)
		}
	}
	tags := []string{"os:debian"}
	for _, c := range []struct {
		rule Rule
		id   AccountId
		want bool
	}{
		{Rule{}, 7, true},
		{Rule{AccountId: 7}, 7, true},
		{Rule{AccountId: 8}, 7, false},
		{Rule{AccountTag: "os:debian"}, 7, true},
		{Rule{AccountTag: "os:ubuntu"}, 7, false},
		// the pending account of an onboarding is -1
		{Rule{AccountTag: "os:ubuntu"}, -1, false},
		{Rule{AccountId: 7}, -1, false},
	} {
		if got := c.rule.MatchesAccount(c.id, tags); got != c.want {
			t.Errorf("%+v.MatchesAccount(%d) = %v", c.rule, c.id, got)
		}
	}
}

func TestTagColorText(t *testing.T) {
	if got := TagColorText("debian", ""); got != "auto:"+TagColor("debian", "") {
		t.Errorf("calculated: %q", got)
	}
	if got := TagColorText("debian", "#3b82f6"); got != "#3b82f6" {
		t.Errorf("chosen: %q", got)
	}
}

func TestSimilarTags(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"web-server", "webserver", true},
		{"web.server", "web_server", true},
		{"web-1", "web1", true},
		{"debian", "os:debian", true},
		{"os:debian", "distro:debian", true},
		{"webserver", "webservers", true},
		{"webserver", "webserevr", true},
		{"production", "prodution", true},
		{"monitoring", "monitorign", true},
		{"backups", "backup", true},
		{"web", "db", false},
		{"web", "webs", false},
		{"prod", "production", false},
		{"site", "site-b", false},
		{"site:a", "site:b", false},
		{"env:prod", "env:test", false},
		{"web1", "web2", false},
		{"dc1", "dc12", false},
		{"rack:a", "site:a", false},
		{"a", "x:a", false},
		{"role:web", "role:webs", false},
	} {
		got := SimilarTags(tc.a, []string{tc.b})
		if (len(got) == 1) != tc.want {
			t.Errorf("SimilarTags(%q, %q) = %v, want similar %v", tc.a, tc.b, got, tc.want)
		}
		if back := SimilarTags(tc.b, []string{tc.a}); len(back) != len(got) {
			t.Errorf("SimilarTags is not symmetric for %q, %q", tc.a, tc.b)
		}
	}
	got := SimilarTags("webserver", []string{"webserver", "web-server", "db", "web.server", "web-server"})
	if want := []string{"web-server", "web.server"}; !slices.Equal(got, want) {
		t.Errorf("SimilarTags = %v, want %v", got, want)
	}
}
