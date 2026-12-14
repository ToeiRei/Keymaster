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

// Find returns the rule with the target of r (see [client.Rule.SameTarget]).
func Find(rules []client.Rule, r client.Rule) (client.Rule, bool) {
	for _, o := range rules {
		if o.SameTarget(r) {
			return o, true
		}
	}
	return client.Rule{}, false
}
