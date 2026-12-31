// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file says in words what a rule allows, why it matches and whether it
// lets anyone in.

package tags

import (
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Sentence says in words what r allows; keyName and accountName name the key
// and the account of a rule that is about one.
func Sentence(r client.Rule, keyName, accountName string) string {
	who, where := keyName, accountName
	switch {
	case r.AllKeys():
		who = i18n.T("gui.rules.who_all")
	case r.PublicKeyTag != "":
		who = i18n.T("gui.rules.who_tag", r.PublicKeyTag)
	}
	switch {
	case r.AllAccounts():
		where = i18n.T("gui.rules.where_all")
	case r.AccountTag != "":
		where = i18n.T("gui.rules.where_tag", r.AccountTag)
	}
	return i18n.T("gui.rules.sentence", who, where)
}

// Because says why r is about a key and about an account it matches.
func Because(r client.Rule) (key, account string) {
	key, account = i18n.T("gui.rules.because_key"), i18n.T("gui.rules.because_account")
	switch {
	case r.AllKeys():
		key = i18n.T("gui.rules.because_all_keys")
	case r.PublicKeyTag != "":
		key = i18n.T("gui.rules.because_key_tag", r.PublicKeyTag)
	}
	switch {
	case r.AllAccounts():
		account = i18n.T("gui.rules.because_all_accounts")
	case r.AccountTag != "":
		account = i18n.T("gui.rules.because_account_tag", r.AccountTag)
	}
	return key, account
}

// idle says why the rule of r lets nobody in, "" if it does. An expired rule
// says so itself.
func (r ruleRecord) idle(now time.Time) string {
	x := r.rule
	switch {
	case client.Expired(x.ExpiresAt, now):
		return ""
	case r.keys == 0 && r.expiredKeys > 0:
		return i18n.T("gui.rules.idle_keys_expired")
	case r.keys == 0 && x.PublicKeyTag != "":
		return i18n.T("gui.rules.idle_key_tag", x.PublicKeyTag)
	case r.keys == 0:
		return i18n.T("gui.rules.idle_no_key")
	case r.accounts == 0 && x.AccountTag != "":
		return i18n.T("gui.rules.idle_account_tag", x.AccountTag)
	case r.accounts == 0 && x.AccountId != 0:
		return i18n.T("gui.rules.idle_account_off")
	case r.accounts == 0:
		return i18n.T("gui.rules.idle_no_account")
	}
	return ""
}

// covers finds a rule that already allows all another one does.
type covers struct {
	// bySides are the rules in force, by the picks that make their sides
	bySides map[[2]string]client.Rule
	// the tags of each key and account
	keys     map[client.PublicKeyId][]string
	accounts map[client.AccountId][]string
}

func newCovers(rules []client.Rule, keys []client.PublicKey, accounts []client.Account, now time.Time) covers {
	c := covers{map[[2]string]client.Rule{}, map[client.PublicKeyId][]string{}, map[client.AccountId][]string{}}
	for _, r := range rules {
		if !client.Expired(r.ExpiresAt, now) {
			k, a := sidesOf(r)
			c.bySides[[2]string{k, a}] = r
		}
	}
	for _, k := range keys {
		c.keys[k.Id] = k.Tags
	}
	for _, a := range accounts {
		c.accounts[a.Id] = a.Tags
	}
	return c
}

// of is a rule wider than r that lasts at least as long.
func (c covers) of(r client.Rule) (client.Rule, bool) {
	// a side is as wide as the tags of what it names, and everything
	wider := func(own string, tags []string) []string {
		out := []string{own}
		for _, t := range tags {
			out = append(out, sideTag+t)
		}
		if own != sideAll {
			out = append(out, sideAll)
		}
		return out
	}
	key, account := sidesOf(r)
	for _, k := range wider(key, c.keys[r.PublicKeyId]) {
		for _, a := range wider(account, c.accounts[r.AccountId]) {
			if k == key && a == account {
				continue
			}
			x, ok := c.bySides[[2]string{k, a}]
			if ok && (x.ExpiresAt.IsZero() || !r.ExpiresAt.IsZero() && !x.ExpiresAt.Before(r.ExpiresAt)) {
				return x, true
			}
		}
	}
	return client.Rule{}, false
}

// covered says which rule already allows all that r does, "" if none does.
func (set *ruleSet) covered(r client.Rule) string {
	x, ok := set.covers.of(r)
	if !ok {
		return ""
	}
	return i18n.T("gui.rules.covered", shortSide(KeySide(x, set.keys), x.PublicKeyTag), shortSide(AccountSide(x, set.accounts), x.AccountTag))
}

// shortSide is the tag of a side, or else its name.
func shortSide(name, tag string) string {
	if tag != "" {
		return tag
	}
	return name
}
