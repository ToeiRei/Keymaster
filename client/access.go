// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"cmp"
	"slices"
	"time"
)

// Access is a key that reaches an account, and how.
type Access struct {
	PublicKey PublicKey
	// ExpiresAt is when the key stops reaching the account: the latest of its
	// paths, each ending with the earlier of the path's and the key's own
	// expiry. Zero never expires.
	ExpiresAt time.Time
	// AllAccounts is set when a path is a rule for all accounts.
	AllAccounts bool
	// Via are the rules it comes through, by id.
	Via []AccessSource
}

// AccessSource is one rule an Access comes through.
type AccessSource struct {
	Rule RuleId
	// ExpiresAt is the rule's own expiry; zero never expires.
	ExpiresAt time.Time
}

// AccessData is the state ResolveAccess works on. Keys carry their tags.
type AccessData struct {
	Keys  []PublicKey
	Rules []Rule
}

// Expired reports whether an expiry has passed at now. The zero time never
// expires; at the expiry itself it has.
func Expired(expiresAt, now time.Time) bool {
	return !expiresAt.IsZero() && !now.Before(expiresAt)
}

// ResolveAccess works out which keys reach each of accounts (with their
// tags) through the rules of data. Unless expired, rules and keys that
// expired at now are left out. A rule for a key not in data counts for
// nothing. The keys of each account are ordered by id.
func ResolveAccess(data AccessData, accounts []Account, now time.Time, expired bool) map[AccountId][]Access {
	live := func(t time.Time) bool { return expired || !Expired(t, now) }

	keys := make(map[PublicKeyId]PublicKey, len(data.Keys))
	var all []PublicKeyId
	byTag := map[string][]PublicKeyId{}
	for _, k := range data.Keys {
		if !live(k.ExpiresAt) {
			continue
		}
		keys[k.Id] = k
		all = append(all, k.Id)
		for _, tag := range k.Tags {
			byTag[tag] = append(byTag[tag], k.Id)
		}
	}

	type path struct {
		key PublicKeyId
		src AccessSource
		all bool
	}
	paths := make(map[AccountId][]path, len(accounts))
	rules := slices.SortedFunc(slices.Values(data.Rules), func(a, b Rule) int { return cmp.Compare(a.Id, b.Id) })
	for _, r := range rules {
		if !live(r.ExpiresAt) {
			continue
		}
		var ruleKeys []PublicKeyId
		switch {
		case r.PublicKeyId != 0:
			ruleKeys = []PublicKeyId{r.PublicKeyId}
		case r.PublicKeyTag != "":
			ruleKeys = byTag[r.PublicKeyTag]
		default:
			ruleKeys = all
		}
		for _, a := range accounts {
			if !r.MatchesAccount(a.Id, a.Tags) {
				continue
			}
			for _, k := range ruleKeys {
				paths[a.Id] = append(paths[a.Id], path{k, AccessSource{r.Id, r.ExpiresAt}, r.AllAccounts()})
			}
		}
	}

	out := make(map[AccountId][]Access, len(accounts))
	for _, a := range accounts {
		byKey := map[PublicKeyId]*Access{}
		for _, p := range paths[a.Id] {
			k, ok := keys[p.key]
			if !ok {
				continue
			}
			until := earlier(p.src.ExpiresAt, k.ExpiresAt)
			acc := byKey[p.key]
			if acc == nil {
				acc = &Access{PublicKey: k, ExpiresAt: until}
				byKey[p.key] = acc
			} else {
				acc.ExpiresAt = later(acc.ExpiresAt, until)
			}
			acc.AllAccounts = acc.AllAccounts || p.all
			acc.Via = append(acc.Via, p.src)
		}
		list := make([]Access, 0, len(byKey))
		for _, acc := range byKey {
			list = append(list, *acc)
		}
		slices.SortFunc(list, func(x, y Access) int { return cmp.Compare(x.PublicKey.Id, y.PublicKey.Id) })
		out[a.Id] = list
	}
	return out
}

// earlier returns the earlier expiry; zero never expires.
func earlier(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

// later returns the later expiry; zero never expires.
func later(a, b time.Time) time.Time {
	if a.IsZero() || b.IsZero() {
		return time.Time{}
	}
	if b.After(a) {
		return b
	}
	return a
}
