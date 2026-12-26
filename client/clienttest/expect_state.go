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

// ShouldHave checks the client holds facts with every declared attribute:
// keys, accounts, rules and tag metadata.
func (km *Keymaster) ShouldHave(facts ...Fact) {
	km.t.Helper()
	for _, fact := range facts {
		switch f := fact.(type) {
		case KeySpec:
			km.shouldHaveKey(f)
		case AccountSpec:
			km.shouldHaveAccount(f)
		case RuleSpec:
			km.shouldHaveRule(f)
		case TagSpec:
			km.shouldHaveTag(f)
		default:
			km.fatalf("cannot check for %T", fact)
		}
	}
}

func (km *Keymaster) shouldHaveKey(k KeySpec) {
	km.t.Helper()
	id, ok := km.lookupKey(k)
	if !ok {
		km.errorf("key %s does not exist", k)
		return
	}
	got, err := km.call().GetPublicKey(id)
	if err != nil {
		km.errorf("read key %s:\n%s", k, describeError(err))
		return
	}
	if diffs := keyDiffs(k, got); len(diffs) > 0 {
		km.errorf("key %s differs:\n%s", k, strings.Join(diffs, ""))
	}
	listed, err := km.call().ListPublicKeys()
	if err != nil {
		km.errorf("list keys:\n%s", describeError(err))
		return
	}
	i := slices.IndexFunc(listed, func(key client.PublicKey) bool { return key.Id == id })
	if i < 0 {
		km.errorf("key %s is not in the list of keys", k)
		return
	}
	if diffs := keyDiffs(k, listed[i]); len(diffs) > 0 {
		km.errorf("key %s differs in the list of keys:\n%s", k, strings.Join(diffs, ""))
	}
}

func keyDiffs(k KeySpec, got client.PublicKey) []string {
	var diffs []string
	diffs = differs(diffs, "algorithm", k.Algorithm(), got.Algorithm)
	diffs = differs(diffs, "data", k.Data(), got.Data)
	diffs = differs(diffs, "comment", k.commentText(), got.Comment)
	diffs = differs(diffs, "description", k.description, got.Description)
	diffs = differsTags(diffs, k.tags, got.Tags)
	return differsAt(diffs, "expiry", k.expires, got.ExpiresAt)
}

func (km *Keymaster) shouldHaveAccount(a AccountSpec) {
	km.t.Helper()
	id, ok := km.lookupAccount(a)
	if !ok {
		km.errorf("account %s (%s) does not exist", a, a.connection())
		return
	}
	got, err := km.call().GetAccount(id)
	if err != nil {
		km.errorf("read account %s:\n%s", a, describeError(err))
		return
	}
	if diffs := accountDiffs(a, got); len(diffs) > 0 {
		km.errorf("account %s differs:\n%s", a, strings.Join(diffs, ""))
	}
	listed, err := km.call().ListAccounts()
	if err != nil {
		km.errorf("list accounts:\n%s", describeError(err))
		return
	}
	i := slices.IndexFunc(listed, func(account client.Account) bool { return account.Id == id })
	if i < 0 {
		km.errorf("account %s is not in the list of accounts", a)
		return
	}
	if diffs := accountDiffs(a, listed[i]); len(diffs) > 0 {
		km.errorf("account %s differs in the list of accounts:\n%s", a, strings.Join(diffs, ""))
	}
}

func accountDiffs(a AccountSpec, got client.Account) []string {
	var diffs []string
	diffs = differs(diffs, "user", a.user, got.Username)
	diffs = differs(diffs, "host", a.host, got.Host)
	diffs = differs(diffs, "port", a.port, got.Port)
	diffs = differs(diffs, "description", a.description, got.Description)
	diffs = differs(diffs, "active", !a.inactive, got.IsActive)
	diffs = differsTags(diffs, a.tags, got.Tags)
	return differs(diffs, "connector", a.connector, got.Connector)
}

func (km *Keymaster) shouldHaveRule(r RuleSpec) {
	km.t.Helper()
	got, ok := km.lookupRule(r)
	if !ok {
		km.errorf("rule %s does not exist", r.name())
		return
	}
	if diffs := differsAt(nil, "expiry", r.until, got.ExpiresAt); len(diffs) > 0 {
		km.errorf("rule %s differs:\n%s", r.name(), strings.Join(diffs, ""))
	}
}

func (km *Keymaster) shouldHaveTag(t TagSpec) {
	km.t.Helper()
	got, ok := km.lookupTag(t.name)
	if !ok {
		km.errorf("tag %s is not listed", t.name)
		return
	}
	var diffs []string
	diffs = differs(diffs, "color", t.color, got.Color)
	diffs = differs(diffs, "description", t.description, got.Description)
	if t.used != nil {
		diffs = differs(diffs, "used by keys, accounts, rules", *t.used, [3]int{got.PublicKeys, got.Accounts, got.Rules})
	}
	if len(diffs) > 0 {
		km.errorf("tag %s differs:\n%s", t.name, strings.Join(diffs, ""))
	}
}

func (km *Keymaster) lookupTag(name string) (client.Tag, bool) {
	km.t.Helper()
	tags, err := km.call().ListTags()
	if err != nil {
		km.fatalf("list tags:\n%s", describeError(err))
	}
	i := slices.IndexFunc(tags, func(t client.Tag) bool { return t.Name == name })
	if i < 0 {
		return client.Tag{}, false
	}
	return tags[i], true
}

// differsTags compares tags as declared: the client keeps them sorted.
func differsTags(diffs []string, want, got []string) []string {
	if !slices.Equal(want, got) {
		diffs = append(diffs, fmt.Sprintf("  tags: got %q, want %q\n", got, want))
	}
	return diffs
}

func differs[T comparable](diffs []string, field string, want, got T) []string {
	if want != got {
		diffs = append(diffs, fmt.Sprintf("  %s: got %#v, want %#v\n", field, got, want))
	}
	return diffs
}

func differsAt(diffs []string, field string, want, got time.Time) []string {
	if !want.Equal(got) {
		diffs = append(diffs, fmt.Sprintf("  %s: got %s, want %s\n", field, untilText(got), untilText(want)))
	}
	return diffs
}

// ShouldNotHave checks keys, accounts, rules and tags do not exist (any
// more).
func (km *Keymaster) ShouldNotHave(facts ...Fact) {
	km.t.Helper()
	for _, fact := range facts {
		var err error
		switch f := fact.(type) {
		case KeySpec:
			if _, ok := km.lookupKey(f); ok {
				km.errorf("key %s still exists", f)
			}
			continue
		case AccountSpec:
			if _, ok := km.lookupAccount(f); ok {
				km.errorf("account %s still exists", f)
			}
			continue
		case RuleSpec:
			if _, ok := km.lookupRule(f); ok {
				km.errorf("rule %s still exists", f.name())
			}
			continue
		case TagSpec:
			if _, ok := km.lookupTag(f.name); ok {
				km.errorf("tag %s is still listed", f.name)
			}
			continue
		default:
			km.fatalf("cannot check for %T", fact)
		}
		if err == nil {
			km.errorf("%v still exists", fact)
		}
	}
}

// ShouldHaveSameIdsAs checks km and other hold facts under the same ids.
func (km *Keymaster) ShouldHaveSameIdsAs(other *Keymaster, facts ...Fact) {
	km.t.Helper()
	for _, fact := range facts {
		switch f := fact.(type) {
		case KeySpec:
			if mine, theirs := km.keyId(f), other.keyId(f); mine != theirs {
				km.errorf("key %s has id %d here and %d there", f, mine, theirs)
			}
		case AccountSpec:
			if mine, theirs := km.accountId(f), other.accountId(f); mine != theirs {
				km.errorf("account %s has id %d here and %d there", f, mine, theirs)
			}
		default:
			km.fatalf("cannot compare ids of %T", fact)
		}
	}
}

// --- lists ---

// KeyList is a list of keys the client returns.
type KeyList struct {
	km      *Keymaster
	what    string
	expired bool
	// expirable lists say whether to include expired ones
	expirable bool
	list      func(expired bool) ([]client.PublicKey, error)
}

// Keys are all keys.
func (km *Keymaster) Keys() *KeyList {
	return &KeyList{km, "keys", false, false, func(bool) ([]client.PublicKey, error) { return km.call().ListPublicKeys() }}
}

// KeysFor are the keys that reach account through rules.
func (km *Keymaster) KeysFor(a AccountSpec) *KeyList {
	km.t.Helper()
	id := km.accountId(a)
	return &KeyList{km, "keys for " + a.alias, false, true, func(expired bool) ([]client.PublicKey, error) {
		return km.call().ListAccountKeys(id, expired)
	}}
}

// IncludingExpired lists expired ones too.
func (l *KeyList) IncludingExpired() *KeyList {
	l.km.t.Helper()
	if !l.expirable {
		l.km.fatalf("the client lists all %s, expired ones included", l.what)
	}
	including := *l
	including.expired, including.what = true, l.what+" (including expired)"
	return &including
}

func (l *KeyList) get() []string {
	l.km.t.Helper()
	keys, err := l.list(l.expired)
	if err != nil {
		l.km.fatalf("list %s:\n%s", l.what, describeError(err))
	}
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = nameOfKey(key)
	}
	return names
}

// ShouldBe checks the list holds keys, in any order.
func (l *KeyList) ShouldBe(keys ...KeySpec) {
	l.km.t.Helper()
	if diff := setDiff(aliases(keys), l.get()); diff != "" {
		l.km.errorf("%s:\n%s", l.what, diff)
	}
}

// ShouldBeInOrder checks the list holds keys in this order.
func (l *KeyList) ShouldBeInOrder(keys ...KeySpec) {
	l.km.t.Helper()
	if diff := sequenceDiff(aliases(keys), l.get()); diff != "" {
		l.km.errorf("%s in order:\n%s", l.what, diff)
	}
}

// ShouldBeEmpty checks the list is empty.
func (l *KeyList) ShouldBeEmpty() {
	l.km.t.Helper()
	l.ShouldBe()
}

// AccountList is a list of accounts the client returns.
type AccountList struct {
	km        *Keymaster
	what      string
	expired   bool
	expirable bool
	list      func(expired bool) ([]client.Account, error)
}

// Accounts are all accounts.
func (km *Keymaster) Accounts() *AccountList {
	return &AccountList{km, "accounts", false, false, func(bool) ([]client.Account, error) { return km.call().ListAccounts() }}
}

// DirtyAccounts are the active accounts a deploy would change.
func (km *Keymaster) DirtyAccounts() *AccountList {
	return &AccountList{km, "dirty accounts", false, false, func(bool) ([]client.Account, error) { return km.call().ListAccountsDirty() }}
}

// AccountsFor are the accounts key reaches.
func (km *Keymaster) AccountsFor(k KeySpec) *AccountList {
	km.t.Helper()
	id := km.keyId(k)
	return &AccountList{km, "accounts for " + k.alias, false, true, func(expired bool) ([]client.Account, error) {
		return km.call().ListKeyAccounts(id, expired)
	}}
}

// IncludingExpired lists expired ones too.
func (l *AccountList) IncludingExpired() *AccountList {
	l.km.t.Helper()
	if !l.expirable {
		l.km.fatalf("the client has no expired %s to list", l.what)
	}
	including := *l
	including.expired, including.what = true, l.what+" (including expired)"
	return &including
}

func (l *AccountList) get() []string {
	l.km.t.Helper()
	accounts, err := l.list(l.expired)
	if err != nil {
		l.km.fatalf("list %s:\n%s", l.what, describeError(err))
	}
	names := make([]string, len(accounts))
	for i, account := range accounts {
		names[i] = l.km.nameOfAccount(account)
	}
	return names
}

// ShouldBe checks the list holds accounts, in any order.
func (l *AccountList) ShouldBe(accounts ...AccountSpec) {
	l.km.t.Helper()
	if diff := setDiff(aliases(accounts), l.get()); diff != "" {
		l.km.errorf("%s:\n%s", l.what, diff)
	}
}

// ShouldBeInOrder checks the list holds accounts in this order.
func (l *AccountList) ShouldBeInOrder(accounts ...AccountSpec) {
	l.km.t.Helper()
	if diff := sequenceDiff(aliases(accounts), l.get()); diff != "" {
		l.km.errorf("%s in order:\n%s", l.what, diff)
	}
}

// ShouldBeEmpty checks the list is empty.
func (l *AccountList) ShouldBeEmpty() {
	l.km.t.Helper()
	l.ShouldBe()
}

// RuleList is the list of rules the client returns.
type RuleList struct {
	km      *Keymaster
	what    string
	expired bool
}

// Rules are all rules.
func (km *Keymaster) Rules() *RuleList { return &RuleList{km, "rules", false} }

// IncludingExpired lists expired ones too.
func (l *RuleList) IncludingExpired() *RuleList {
	return &RuleList{l.km, l.what + " (including expired)", true}
}

// ShouldBe checks the list holds rules with their expiries, in any order.
func (l *RuleList) ShouldBe(rules ...RuleSpec) {
	l.km.t.Helper()
	got, err := l.km.call().ListRules(l.expired)
	if err != nil {
		l.km.fatalf("list %s:\n%s", l.what, describeError(err))
	}
	names := make([]string, len(got))
	for i, r := range got {
		names[i] = l.km.nameOfRule(r) + " " + untilText(r.ExpiresAt)
	}
	if diff := setDiff(aliases(rules), names); diff != "" {
		l.km.errorf("%s:\n%s", l.what, diff)
	}
}

// ShouldBeEmpty checks the list is empty.
func (l *RuleList) ShouldBeEmpty() {
	l.km.t.Helper()
	l.ShouldBe()
}

// TagList is the list of tags the client returns.
type TagList struct{ km *Keymaster }

// Tags are the tags in use or with metadata.
func (km *Keymaster) Tags() TagList { return TagList{km} }

// ShouldBe checks the list holds tags by name, in any order;
// [Keymaster.ShouldHave] checks their metadata.
func (l TagList) ShouldBe(tags ...TagSpec) {
	l.km.t.Helper()
	got, err := l.km.call().ListTags()
	if err != nil {
		l.km.fatalf("list tags:\n%s", describeError(err))
	}
	want, names := make([]string, len(tags)), make([]string, len(got))
	for i, t := range tags {
		want[i] = t.name
	}
	for i, t := range got {
		names[i] = t.Name
	}
	if diff := setDiff(want, names); diff != "" {
		l.km.errorf("tags:\n%s", diff)
	}
}

// ShouldBeEmpty checks no tag is listed.
func (l TagList) ShouldBeEmpty() {
	l.km.t.Helper()
	l.ShouldBe()
}

// AccessList is the keys that reach an account now, as the client works
// them out.
type AccessList struct {
	km      *Keymaster
	account AccountSpec
}

// AccessOf is the access to account.
func (km *Keymaster) AccessOf(a AccountSpec) AccessList { return AccessList{km, a} }

// ShouldBe checks the account is reached by exactly access, in any order.
func (l AccessList) ShouldBe(access ...AccessSpec) {
	l.km.t.Helper()
	got, err := l.km.call().ListAccountAccess(l.km.accountId(l.account))
	if err != nil {
		l.km.fatalf("list the access to %s:\n%s", l.account, describeError(err))
	}
	names := make([]string, len(got))
	for i, a := range got {
		names[i] = l.km.nameOfAccess(a)
	}
	if diff := setDiff(aliases(access), names); diff != "" {
		l.km.errorf("access to %s:\n%s", l.account, diff)
	}
}

// ShouldBeEmpty checks no key reaches the account.
func (l AccessList) ShouldBeEmpty() {
	l.km.t.Helper()
	l.ShouldBe()
}

// nameOfAccess writes access as [AccessSpec.String] does.
func (km *Keymaster) nameOfAccess(a client.Access) string {
	via := make([]string, len(a.Via))
	for i, source := range a.Via {
		via[i] = km.ruleName(source.Rule) + " " + untilText(source.ExpiresAt)
	}
	return accessText(nameOfKey(a.PublicKey), a.ExpiresAt, a.AllAccounts, via)
}

func aliases[T fmt.Stringer](specs []T) []string {
	names := make([]string, len(specs))
	for i, s := range specs {
		names[i] = s.String()
	}
	return names
}

// --- dirty state ---

// ShouldBeDirty checks a deploy would change accounts.
func (km *Keymaster) ShouldBeDirty(accounts ...AccountSpec) {
	km.t.Helper()
	km.shouldBeDirty(accounts, true)
}

// ShouldBeClean checks a deploy would not change accounts.
func (km *Keymaster) ShouldBeClean(accounts ...AccountSpec) {
	km.t.Helper()
	km.shouldBeDirty(accounts, false)
}

func (km *Keymaster) shouldBeDirty(accounts []AccountSpec, want bool) {
	km.t.Helper()
	listed, err := km.call().ListAccountsDirty()
	if err != nil {
		km.fatalf("list dirty accounts:\n%s", describeError(err))
	}
	for _, a := range accounts {
		account, err := km.call().GetAccount(km.accountId(a))
		if err != nil {
			km.fatalf("read %s:\n%s", a, describeError(err))
		}
		dirty, err := km.call().IsAccountDirty(account.Id)
		if err != nil {
			km.errorf("is %s dirty:\n%s", a, describeError(err))
			continue
		}
		inList := slices.ContainsFunc(listed, func(l client.Account) bool { return l.Id == account.Id })
		if dirty != want {
			km.errorf("%s: dirty is %t, want %t", a, dirty, want)
		}
		if wantListed := want && !a.inactive; inList != wantListed {
			km.errorf("%s: listed as dirty is %t, want %t", a, inList, wantListed)
		}
	}
}

// ShouldHaveKeyVersion checks the serial stored for the account's system key.
func (km *Keymaster) ShouldHaveKeyVersion(a AccountSpec, serial int) {
	km.t.Helper()
	account, err := km.call().GetAccount(km.accountId(a))
	if err != nil {
		km.fatalf("read %s:\n%s", a, describeError(err))
	}
	if account.Serial != serial {
		km.errorf("%s has key version %d, want %d", a, account.Serial, serial)
	}
}

// ShouldUseSecretGeneration checks the account's stored secret holds the
// system key of generation gen: 0 at first, one more per rotation.
func (km *Keymaster) ShouldUseSecretGeneration(a AccountSpec, gen int) {
	km.t.Helper()
	account, err := km.call().GetAccount(km.accountId(a))
	if err != nil {
		km.fatalf("read %s:\n%s", a, describeError(err))
	}
	if got := secretGen(account); got != gen {
		km.errorf("%s stores a secret of generation %d, want %d", a, got, gen)
	}
}
