// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package ruleset answers questions about a list of rules, as ListRules
// returns them, for any client: it works on the client's domain types only.
package ruleset

import (
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// Count counts the rules that match: unexpired at now, and all.
func Count(rules []client.Rule, now time.Time, match func(client.Rule) bool) (int, int) {
	active, total := 0, 0
	for _, r := range rules {
		if match(r) {
			total++
			if !client.Expired(r.ExpiresAt, now) {
				active++
			}
		}
	}
	return active, total
}

// AllAccounts reports whether an unexpired rule gives k to all accounts, by
// its id or one of its tags.
func AllAccounts(rules []client.Rule, k client.PublicKey, now time.Time) bool {
	for _, r := range rules {
		if r.AllAccounts() && r.MatchesKey(k) && !client.Expired(r.ExpiresAt, now) {
			return true
		}
	}
	return false
}

// Reach is what the rules give one key, for key lists.
type Reach struct {
	// AllAccounts: an unexpired rule gives the key to all accounts.
	AllAccounts bool
	// ActiveRules and TotalRules count the rules naming the key, unexpired
	// and all.
	ActiveRules, TotalRules int
	// ActiveAccounts counts the accounts the key reaches without expired
	// keys and rules, as ListKeyAccounts does; TotalAccounts with them.
	ActiveAccounts, TotalAccounts int
	// Accounts are the accounts the key reaches, expired ones included.
	Accounts []client.AccountId
}

// Reaches is the [Reach] of every key in data.
func Reaches(data client.AccessData, accounts []client.Account, now time.Time) map[client.PublicKeyId]Reach {
	out := make(map[client.PublicKeyId]Reach, len(data.Keys))
	active := map[client.PublicKeyId]int{}
	for _, access := range client.ResolveAccess(data, accounts, now, false) {
		for _, a := range access {
			active[a.PublicKey.Id]++
		}
	}
	reached := map[client.PublicKeyId][]client.AccountId{}
	all := client.ResolveAccess(data, accounts, now, true)
	for _, acc := range accounts {
		for _, a := range all[acc.Id] {
			reached[a.PublicKey.Id] = append(reached[a.PublicKey.Id], acc.Id)
		}
	}
	for _, pk := range data.Keys {
		activeRules, totalRules := Count(data.Rules, now, func(r client.Rule) bool { return r.MatchesKey(pk) })
		out[pk.Id] = Reach{AllAccounts(data.Rules, pk, now), activeRules, totalRules, active[pk.Id], len(reached[pk.Id]), reached[pk.Id]}
	}
	return out
}

// Coverage is what the rules give one account, for account lists.
type Coverage struct {
	// ActiveRules and TotalRules count the rules matching the account,
	// unexpired and all.
	ActiveRules, TotalRules int
	// ActiveKeys counts the keys ListAccountKeys gives without expired keys
	// and rules, TotalKeys with them.
	ActiveKeys, TotalKeys int
}

// Coverages is the [Coverage] of every account.
func Coverages(data client.AccessData, accounts []client.Account, now time.Time) map[client.AccountId]Coverage {
	active, total := client.ResolveAccess(data, accounts, now, false), client.ResolveAccess(data, accounts, now, true)
	out := make(map[client.AccountId]Coverage, len(accounts))
	for _, a := range accounts {
		activeRules, totalRules := Count(data.Rules, now, func(r client.Rule) bool { return r.MatchesAccount(a.Id, a.Tags) })
		out[a.Id] = Coverage{activeRules, totalRules, len(active[a.Id]), len(total[a.Id])}
	}
	return out
}

// Targets are the active accounts the reaches name, in the order of
// accounts: where a deploy or verify of those keys goes. Expired keys count,
// so a deploy also removes them.
func Targets(accounts []client.Account, reaches ...Reach) []client.Account {
	in := map[client.AccountId]bool{}
	for _, r := range reaches {
		for _, id := range r.Accounts {
			in[id] = true
		}
	}
	var out []client.Account
	for _, a := range accounts {
		if a.IsActive && in[a.Id] {
			out = append(out, a)
		}
	}
	return out
}

// Find returns the rule with the target of r (see [client.Rule.SameTarget]).
func Find(rules []client.Rule, r client.Rule) (client.Rule, bool) {
	for _, o := range rules {
		if o.SameTarget(r) {
			return o, true
		}
	}
	return client.Rule{}, false
}
