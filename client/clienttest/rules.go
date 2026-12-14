// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// KeySide is what a rule gives: a [KeySpec], [KeysTagged] or [AllKeys].
type KeySide interface {
	keySide(km *Keymaster) (client.PublicKeyId, string)
	String() string
}

// AccountSide is whom a rule gives to: an [AccountSpec], [AccountsTagged] or
// [AllAccounts].
type AccountSide interface {
	accountSide(km *Keymaster) (client.AccountId, string)
	String() string
}

type keysTagged string

// KeysTagged are the keys with tag, now and later.
func KeysTagged(tag string) KeySide { return keysTagged(tag) }

func (t keysTagged) keySide(*Keymaster) (client.PublicKeyId, string) { return 0, string(t) }
func (t keysTagged) String() string                                  { return "#" + string(t) }

type accountsTagged string

// AccountsTagged are the accounts with tag, now and later.
func AccountsTagged(tag string) AccountSide { return accountsTagged(tag) }

func (t accountsTagged) accountSide(*Keymaster) (client.AccountId, string) { return 0, string(t) }
func (t accountsTagged) String() string                                    { return "#" + string(t) }

type allKeys struct{}

// AllKeys is every key, now and later.
var AllKeys KeySide = allKeys{}

func (allKeys) keySide(*Keymaster) (client.PublicKeyId, string) { return 0, "" }
func (allKeys) String() string                                  { return "*" }

type allAccounts struct{}

// AllAccounts is every account, now and later.
var AllAccounts AccountSide = allAccounts{}

func (allAccounts) accountSide(*Keymaster) (client.AccountId, string) { return 0, "" }
func (allAccounts) String() string                                    { return "*" }

func (k KeySpec) keySide(km *Keymaster) (client.PublicKeyId, string) {
	return km.keyIdOrMissing(k), ""
}

func (a AccountSpec) accountSide(km *Keymaster) (client.AccountId, string) {
	return km.accountIdOrMissing(a), ""
}

// RuleSpec is a rule that gives keys to accounts, by default never expiring.
// Its keys and accounts are its identity.
type RuleSpec struct {
	keys     KeySide
	accounts AccountSide
	until    time.Time
}

// Rule declares that keys may log in to accounts.
func Rule(keys KeySide, accounts AccountSide) RuleSpec { return RuleSpec{keys, accounts, Never} }

// Until makes the rule expire at.
func (r RuleSpec) Until(at time.Time) RuleSpec { r.until = at; return r }

func (r RuleSpec) String() string {
	return fmt.Sprintf("%s -> %s %s", r.keys, r.accounts, untilText(r.until))
}

// name is the rule without its expiry: its identity.
func (r RuleSpec) name() string { return fmt.Sprintf("%s -> %s", r.keys, r.accounts) }

// mustBeNormalized stops a lookup by tags the client would store otherwise:
// write them as stored, see [KeySpec.Tagged]. Tags written otherwise are for
// Try forms that test the normalization.
func (r RuleSpec) mustBeNormalized(km *Keymaster) {
	km.t.Helper()
	for _, side := range []fmt.Stringer{r.keys, r.accounts} {
		tag, ok := strings.CutPrefix(side.String(), "#")
		if normalized, err := client.NormalizeTag(tag); ok && (err != nil || normalized != tag) {
			km.fatalf("rule %s: declare the tag %q as the client stores it", r.name(), tag)
		}
	}
}

// rule is r for the client, with the ids of its records in km.
func (r RuleSpec) rule(km *Keymaster) client.Rule {
	keyId, keyTag := r.keys.keySide(km)
	accountId, accountTag := r.accounts.accountSide(km)
	return client.Rule{0, keyId, keyTag, accountId, accountTag, r.until}
}

// TagSpec is a tag's metadata: by default none.
type TagSpec struct {
	name        string
	color       string
	description string
	used        *[3]int
}

// Tag declares the tag name.
func Tag(name string) TagSpec { return TagSpec{name: name} }

func (t TagSpec) Colored(color string) TagSpec  { t.color = color; return t }
func (t TagSpec) Described(text string) TagSpec { t.description = text; return t }
func (t TagSpec) String() string                { return "tag " + t.name }

// Used declares how many keys, accounts and rules use the tag, for
// [Keymaster.ShouldHave].
func (t TagSpec) Used(keys, accounts, rules int) TagSpec {
	t.used = &[3]int{keys, accounts, rules}
	return t
}

// AccessSpec is a key that reaches an account as [client.Access] lists it:
// by default never expiring, through no rule and not for all accounts.
type AccessSpec struct {
	key         KeySpec
	until       time.Time
	allAccounts bool
	via         []RuleSpec
}

// Access declares that key reaches the account.
func Access(key KeySpec) AccessSpec { return AccessSpec{key: key, until: Never} }

// Until is when the key stops reaching the account, as the client works it
// out; declare it, do not compute it.
func (a AccessSpec) Until(at time.Time) AccessSpec { a.until = at; return a }

// ForAllAccounts marks access through a rule for all accounts.
func (a AccessSpec) ForAllAccounts() AccessSpec { a.allAccounts = true; return a }

// Via are the rules the key comes through, with their own expiries.
func (a AccessSpec) Via(rules ...RuleSpec) AccessSpec { a.via = rules; return a }

func (a AccessSpec) String() string {
	return accessText(a.key.alias, a.until, a.allAccounts, aliases(a.via))
}

// accessText writes access alike for [AccessSpec] and what the client lists.
func accessText(key string, until time.Time, allAccounts bool, via []string) string {
	text := fmt.Sprintf("%s %s", key, untilText(until))
	if allAccounts {
		text += " for all accounts"
	}
	via = slices.Sorted(slices.Values(via))
	return text + " via [" + strings.Join(via, "; ") + "]"
}

// [KeySpec], [keysTagged] and [allKeys] implement [KeySide].
var (
	_ KeySide = KeySpec{}
	_ KeySide = keysTagged("")
	_ KeySide = allKeys{}
)

// [AccountSpec], [accountsTagged] and [allAccounts] implement [AccountSide].
var (
	_ AccountSide = AccountSpec{}
	_ AccountSide = accountsTagged("")
	_ AccountSide = allAccounts{}
)
