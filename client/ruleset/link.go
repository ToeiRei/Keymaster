// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ruleset

import (
	"context"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// Link is how one key reaches one account.
type Link struct {
	// Direct is the rule for just this key and this account, expired or not;
	// without one its id is zero.
	Direct client.Rule
	// Others are the unexpired rules that give the key to the account by a
	// tag or to all; they reach further than the two.
	Others []client.Rule
}

// LinkOf finds the rules that give k to a.
func LinkOf(rules []client.Rule, k client.PublicKey, a client.Account, now time.Time) Link {
	var l Link
	for _, r := range rules {
		switch {
		case !r.MatchesKey(k) || !r.MatchesAccount(a.Id, a.Tags):
		case r.PublicKeyId != 0 && r.AccountId != 0:
			l.Direct = r
		case !client.Expired(r.ExpiresAt, now):
			l.Others = append(l.Others, r)
		}
	}
	return l
}

// Linked reports an unexpired direct rule.
func (l Link) Linked(now time.Time) bool {
	return l.Direct.Id != 0 && !client.Expired(l.Direct.ExpiresAt, now)
}

// Relink collects the rules to create and delete for links switched on and
// off.
type Relink struct {
	Create []client.Rule
	Delete []client.RuleId
}

// Set gives k to a or takes it away. A link that is so already keeps its
// rule and expiry; an expired one is replaced by one that never expires.
func (c *Relink) Set(k client.PublicKeyId, a client.AccountId, l Link, on bool, now time.Time) {
	if on == l.Linked(now) {
		return
	}
	if l.Direct.Id != 0 {
		c.Delete = append(c.Delete, l.Direct.Id)
	}
	if on {
		c.Create = append(c.Create, client.Rule{PublicKeyId: k, AccountId: a})
	}
}

// Empty reports that there is nothing to change.
func (c Relink) Empty() bool { return len(c.Create) == 0 && len(c.Delete) == 0 }

// Save makes the changes, all or none. Only taking access away needs no
// server password.
func (c Relink) Save(ctx context.Context, cl client.Client) error {
	if len(c.Create) == 0 {
		return cl.DeleteRules(ctx, c.Delete...)
	}
	return cl.ChangeRules(ctx, c.Create, c.Delete)
}
