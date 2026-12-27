// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package api

import (
	"hash/fnv"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/toeirei/keymaster/v2/i18n"
)

// MaxTagLength is the longest tag NormalizeTag accepts.
const MaxTagLength = 64

// Tag is a tag in use by a key, an account or a rule, or one that has
// metadata. Tags need no record of their own; Color and Description are
// optional.
type Tag struct {
	Name string
	// Color is the color chosen for the tag: a name from TagColors or
	// #rrggbb. Empty means the calculated one, see TagColor.
	Color       string
	Description string
	PublicKeys  int
	Accounts    int
	Rules       int
}

// Uses is how often the tag is in use.
func (t Tag) Uses() int { return t.PublicKeys + t.Accounts + t.Rules }

// NormalizeTag trims and lowercases tag and checks it: it starts with a
// letter or digit, then holds letters, digits and . _ : / - only, and is at
// most MaxTagLength long. "os:debian" is a convention, not syntax.
func NormalizeTag(tag string) (string, error) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" {
		return "", i18n.NewError("errors.client.tag_empty")
	}
	if len(tag) > MaxTagLength {
		return "", i18n.NewError("errors.client.tag_too_long", tag, MaxTagLength)
	}
	for i, r := range tag {
		alnum := r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
		if !alnum && (i == 0 || !strings.ContainsRune("._:/-", r)) {
			return "", i18n.NewError("errors.client.tag_invalid", tag)
		}
	}
	return tag, nil
}

// NormalizeTags normalizes every tag and returns them sorted, without
// duplicates. The first invalid tag is the error.
func NormalizeTags(tags []string) ([]string, error) {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		normalized, err := NormalizeTag(tag)
		if err != nil {
			return nil, err
		}
		out = append(out, normalized)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// HasTags reports whether have holds every tag of want.
func HasTags(have, want []string) bool {
	for _, tag := range want {
		if !slices.Contains(have, tag) {
			return false
		}
	}
	return true
}

// SimilarTags returns the names that look like variants of name, sorted:
// the same apart from the separators . - _ : / ("web-server",
// "webserver"), the same value with or without a prefix ("debian",
// "os:debian", "distro:debian"), or a typo or plural apart (one edit from
// 4 characters, two from 8). Names that differ only in digits ("web1",
// "web2"), by an added separated word ("site", "site-b") or in the value
// after a shared prefix ("site:a", "site:b") are not variants. name itself
// is left out.
func SimilarTags(name string, names []string) []string {
	var out []string
	for _, other := range names {
		if other != name && similarTags(name, other) {
			out = append(out, other)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// similarTags reports whether a and b look like variants of each other.
func similarTags(a, b string) bool {
	sa, sb := squashTag(a), squashTag(b)
	if sa == sb {
		return true
	}
	pa, va, nsA := strings.Cut(a, ":")
	pb, vb, nsB := strings.Cut(b, ":")
	if nsA && nsB && pa == pb {
		// the same prefix: only the values tell them apart
		a, b = va, vb
		sa, sb = squashTag(va), squashTag(vb)
	} else {
		va, vb = squashTag(va), squashTag(vb)
		switch {
		case nsA && nsB && len(va) >= 3 && va == vb,
			nsA && len(va) >= 3 && va == sb,
			nsB && len(vb) >= 3 && vb == sa:
			return true
		}
	}
	if stripDigits(sa) == stripDigits(sb) || addsWord(a, b) || addsWord(b, a) {
		return false
	}
	shorter := min(len(sa), len(sb))
	switch d := editDistance(sa, sb); {
	case shorter >= 8:
		return d <= 2
	case shorter >= 4:
		return d <= 1
	}
	return false
}

// addsWord reports whether long is short with a separated word added, like
// "site-b" to "site".
func addsWord(short, long string) bool {
	rest, ok := strings.CutPrefix(long, short)
	return ok && rest != "" && strings.ContainsRune("._:/-", rune(rest[0]))
}

// squashTag is tag without its separators.
func squashTag(tag string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("._:/-", r) {
			return -1
		}
		return r
	}, tag)
}

func stripDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return -1
		}
		return r
	}, s)
}

// editDistance is the Levenshtein distance of a and b, by byte: tags are
// ASCII.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// TagColors are the color names a tag can be given. Frontends map them onto
// their theme, so they look right in light and dark ones alike.
var TagColors = []string{"gray", "red", "orange", "yellow", "green", "cyan", "blue", "magenta"}

// TagColorAuto stands for the calculated color where a word is needed.
const TagColorAuto = "auto"

// ParseTagColor checks a tag color and returns it normalized: empty (the
// calculated color; TagColorAuto is taken for it too), a name from
// TagColors, or a hex color #rgb or #rrggbb, returned as lowercase #rrggbb.
func ParseTagColor(color string) (string, error) {
	color = strings.ToLower(strings.TrimSpace(color))
	if color == TagColorAuto {
		return "", nil
	}
	if color == "" || slices.Contains(TagColors, color) {
		return color, nil
	}
	hex, ok := strings.CutPrefix(color, "#")
	if ok && (len(hex) == 3 || len(hex) == 6) && strings.Trim(hex, "0123456789abcdef") == "" {
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		return "#" + hex, nil
	}
	return "", i18n.NewError("errors.client.tag_color_invalid", color, strings.Join(TagColors, ", "))
}

// NormalizeTagDescription trims a tag description and rejects control
// characters, which would reach terminals as they are.
func NormalizeTagDescription(description string) (string, error) {
	description = strings.TrimSpace(description)
	if strings.ContainsFunc(description, unicode.IsControl) {
		return "", i18n.NewError("errors.client.tag_description_invalid")
	}
	return description, nil
}

// TagColorText is a tag's color as one word: the chosen color, or
// TagColorAuto, ":" and the calculated one, e.g. "auto:blue".
func TagColorText(name, color string) string {
	if color != "" {
		return color
	}
	return TagColorAuto + ":" + TagColor(name, "")
}

// TagColor is the color a tag is shown in: color if set, otherwise one of
// TagColors (never gray) derived from the name, the same everywhere and on
// every run.
func TagColor(name, color string) string {
	if color != "" {
		return color
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	hues := TagColors[1:]
	return hues[h.Sum32()%uint32(len(hues))]
}

// RuleId identifies a rule.
type RuleId id

// Rule gives keys to accounts, worked out whenever keys are deployed or
// checked, so keys and accounts tagged later are covered too. Each side is
// one record (PublicKeyId, AccountId), a tag (PublicKeyTag, AccountTag), or
// neither for all keys or all accounts, but not all keys for all accounts.
// The zero ExpiresAt never expires.
type Rule struct {
	Id           RuleId
	PublicKeyId  PublicKeyId
	PublicKeyTag string
	AccountId    AccountId
	AccountTag   string
	ExpiresAt    time.Time
}

// AllKeys reports whether r gives every key.
func (r Rule) AllKeys() bool { return r.PublicKeyId == 0 && r.PublicKeyTag == "" }

// AllAccounts reports whether r gives its keys to every account.
func (r Rule) AllAccounts() bool { return r.AccountId == 0 && r.AccountTag == "" }

// MatchesKey reports whether r names k: all keys, by id or by one of its
// tags. It ignores expiry.
func (r Rule) MatchesKey(k PublicKey) bool {
	return r.AllKeys() || r.PublicKeyId != 0 && k.Id == r.PublicKeyId || r.PublicKeyTag != "" && slices.Contains(k.Tags, r.PublicKeyTag)
}

// MatchesAccount reports whether r names the account id with tags. It
// ignores expiry and whether the account is active.
func (r Rule) MatchesAccount(id AccountId, tags []string) bool {
	return r.AllAccounts() || r.AccountId != 0 && id == r.AccountId || r.AccountTag != "" && slices.Contains(tags, r.AccountTag)
}

// Normalize checks r and returns it with its tags normalized.
func (r Rule) Normalize() (Rule, error) {
	if r.PublicKeyId != 0 && r.PublicKeyTag != "" {
		return Rule{}, i18n.NewError("errors.client.rule_key_side")
	}
	if r.AccountId != 0 && r.AccountTag != "" {
		return Rule{}, i18n.NewError("errors.client.rule_account_side")
	}
	if r.AllKeys() && r.AllAccounts() {
		return Rule{}, i18n.NewError("errors.client.rule_all_to_all")
	}
	var err error
	if r.PublicKeyTag != "" {
		if r.PublicKeyTag, err = NormalizeTag(r.PublicKeyTag); err != nil {
			return Rule{}, err
		}
	}
	if r.AccountTag != "" {
		if r.AccountTag, err = NormalizeTag(r.AccountTag); err != nil {
			return Rule{}, err
		}
	}
	return r, nil
}

// SameTarget reports whether r and o name the same keys and accounts.
func (r Rule) SameTarget(o Rule) bool {
	return r.PublicKeyId == o.PublicKeyId && r.PublicKeyTag == o.PublicKeyTag &&
		r.AccountId == o.AccountId && r.AccountTag == o.AccountTag
}
