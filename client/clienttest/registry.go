// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"fmt"
	"maps"
	"sync"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

// registry maps the aliases of one Keymaster's records to their ids. Ids of
// records the scenario did not create itself, as by onboarding or an import,
// are found by their natural identity: keys by material, accounts by user
// and host.
type registry struct {
	mu             sync.Mutex
	keys           map[string]client.PublicKeyId
	accounts       map[string]client.AccountId
	keyAliases     map[client.PublicKeyId]string
	accountAliases map[client.AccountId]string
	rules          map[string]client.RuleId
	ruleNames      map[client.RuleId]string
}

func newRegistry() *registry {
	return &registry{
		keys:           map[string]client.PublicKeyId{},
		accounts:       map[string]client.AccountId{},
		keyAliases:     map[client.PublicKeyId]string{},
		accountAliases: map[client.AccountId]string{},
		rules:          map[string]client.RuleId{},
		ruleNames:      map[client.RuleId]string{},
	}
}

func (r *registry) addKey(alias string, id client.PublicKeyId) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys[alias], r.keyAliases[id] = id, alias
}

func (r *registry) addAccount(alias string, id client.AccountId) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.accounts[alias], r.accountAliases[id] = id, alias
}

func (r *registry) addRule(spec RuleSpec, id client.RuleId) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules[spec.name()], r.ruleNames[id] = id, spec.name()
}

// lookupRule is the id of the rule for the keys and accounts of spec, if it
// exists.
func (km *Keymaster) lookupRule(spec RuleSpec) (client.Rule, bool) {
	want := spec.rule(km)
	rules, err := km.call().ListRules(true)
	if err != nil {
		km.fatalf("list rules to find %s: %v", spec.name(), err)
	}
	for _, r := range rules {
		if r.SameTarget(want) {
			km.reg.addRule(spec, r.Id)
			return r, true
		}
	}
	return client.Rule{}, false
}

// ruleId is the id of the rule of spec, which must exist.
func (km *Keymaster) ruleId(spec RuleSpec) client.RuleId {
	km.t.Helper()
	r, ok := km.lookupRule(spec)
	if !ok {
		km.fatalf("rule %s does not exist", spec.name())
	}
	return r.Id
}

// ruleIdOrMissing is the id of the rule of spec, or of one gone or that never
// existed: the last one the registry saw, or one that does not exist.
func (km *Keymaster) ruleIdOrMissing(spec RuleSpec) client.RuleId {
	if r, ok := km.lookupRule(spec); ok {
		return r.Id
	}
	km.reg.mu.Lock()
	defer km.reg.mu.Unlock()
	if id, ok := km.reg.rules[spec.name()]; ok {
		return id
	}
	return missingId
}

// ruleName names a rule id in messages: by the rule, while it exists or was
// seen.
func (km *Keymaster) ruleName(id client.RuleId) string {
	km.reg.mu.Lock()
	name, ok := km.reg.ruleNames[id]
	km.reg.mu.Unlock()
	if ok {
		return name
	}
	rules, err := km.call().ListRules(true)
	if err == nil {
		for _, r := range rules {
			if r.Id == id {
				return km.nameOfRule(r)
			}
		}
	}
	return fmt.Sprintf("rule#%d", id)
}

// nameOfRule names a rule read from the client, without its expiry.
func (km *Keymaster) nameOfRule(r client.Rule) string {
	keys, accounts := "*", "*"
	switch {
	case r.PublicKeyId != 0:
		keys = km.keyName(r.PublicKeyId)
	case r.PublicKeyTag != "":
		keys = "#" + r.PublicKeyTag
	}
	switch {
	case r.AccountId != 0:
		accounts = km.accountName(r.AccountId)
	case r.AccountTag != "":
		accounts = "#" + r.AccountTag
	}
	return keys + " -> " + accounts
}

// lookupKey is the id of k, if it exists.
func (km *Keymaster) lookupKey(k KeySpec) (client.PublicKeyId, bool) {
	km.reg.mu.Lock()
	id, ok := km.reg.keys[k.alias]
	km.reg.mu.Unlock()
	if ok {
		return id, true
	}
	keys, err := km.call().ListPublicKeys()
	if err != nil {
		km.fatalf("list keys to find %s: %v", k, err)
	}
	for _, key := range keys {
		if key.Data == k.Data() {
			km.reg.addKey(k.alias, key.Id)
			return key.Id, true
		}
	}
	return 0, false
}

// keyId is the id of k, which must exist.
func (km *Keymaster) keyId(k KeySpec) client.PublicKeyId {
	km.t.Helper()
	id, ok := km.lookupKey(k)
	if !ok {
		km.fatalf("key %s does not exist", k)
	}
	return id
}

// missingId is the id of what was never created.
const missingId = 1 << 30

// keyIdOrMissing is the id of k, or one that does not exist.
func (km *Keymaster) keyIdOrMissing(k KeySpec) client.PublicKeyId {
	if id, ok := km.lookupKey(k); ok {
		return id
	}
	return missingId
}

// accountIdOrMissing is the id of a, or one that does not exist.
func (km *Keymaster) accountIdOrMissing(a AccountSpec) client.AccountId {
	if id, ok := km.lookupAccount(a); ok {
		return id
	}
	return missingId
}

// lookupAccount is the id of a, if it exists.
func (km *Keymaster) lookupAccount(a AccountSpec) (client.AccountId, bool) {
	km.reg.mu.Lock()
	id, ok := km.reg.accounts[a.alias]
	km.reg.mu.Unlock()
	if ok {
		return id, true
	}
	accounts, err := km.call().ListAccounts()
	if err != nil {
		km.fatalf("list accounts to find %s: %v", a, err)
	}
	for _, account := range accounts {
		if account.Username == a.user && account.Host == a.host {
			km.reg.addAccount(a.alias, account.Id)
			return account.Id, true
		}
	}
	return 0, false
}

// accountId is the id of a, which must exist.
func (km *Keymaster) accountId(a AccountSpec) client.AccountId {
	km.t.Helper()
	id, ok := km.lookupAccount(a)
	if !ok {
		km.fatalf("account %s (%s) does not exist", a, a.connection())
	}
	return id
}

func (km *Keymaster) accountIds(accounts []AccountSpec) []client.AccountId {
	km.t.Helper()
	ids := make([]client.AccountId, len(accounts))
	for i, a := range accounts {
		ids[i] = km.accountId(a)
	}
	return ids
}

// keyName names a key id in messages.
func (km *Keymaster) keyName(id client.PublicKeyId) string {
	km.reg.mu.Lock()
	alias, ok := km.reg.keyAliases[id]
	km.reg.mu.Unlock()
	if ok {
		return alias
	}
	if key, err := km.call().GetPublicKey(id); err == nil {
		return nameOfKey(key)
	}
	return fmt.Sprintf("key#%d", id)
}

// accountName names an account id in messages.
func (km *Keymaster) accountName(id client.AccountId) string {
	km.reg.mu.Lock()
	alias, ok := km.reg.accountAliases[id]
	km.reg.mu.Unlock()
	if ok {
		return alias
	}
	if account, err := km.call().GetAccount(id); err == nil {
		return km.nameOfAccount(account)
	}
	return fmt.Sprintf("account#%d", id)
}

// save copies the aliases, for [registry.restore].
func (r *registry) save() *registry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return &registry{sync.Mutex{}, maps.Clone(r.keys), maps.Clone(r.accounts), maps.Clone(r.keyAliases), maps.Clone(r.accountAliases), maps.Clone(r.rules), maps.Clone(r.ruleNames)}
}

// restore puts back the aliases of saved, as after a rollback.
func (r *registry) restore(saved *registry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys, r.accounts, r.keyAliases, r.accountAliases = saved.keys, saved.accounts, saved.keyAliases, saved.accountAliases
	r.rules, r.ruleNames = saved.rules, saved.ruleNames
}

// forget drops every alias, as an import may have given their ids to other
// records; they are found again by their natural identity.
func (r *registry) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.keys)
	clear(r.accounts)
	clear(r.keyAliases)
	clear(r.accountAliases)
	clear(r.rules)
	clear(r.ruleNames)
}

// nameOfKey names a key read from the client by its material.
func nameOfKey(key client.PublicKey) string {
	if alias, ok := aliasOfData(key.Data); ok {
		return alias
	}
	return fmt.Sprintf("undeclared key %s %.12s… %q", key.Algorithm, key.Data, key.Comment)
}

// nameOfAccount names an account read from the client.
func (km *Keymaster) nameOfAccount(account client.Account) string {
	km.reg.mu.Lock()
	alias, ok := km.reg.accountAliases[account.Id]
	km.reg.mu.Unlock()
	if ok {
		return alias
	}
	if spec, ok := km.scene.accountAt(stub.TargetName(account.Username, account.Host, account.Port)); ok {
		return spec.alias
	}
	return fmt.Sprintf("undeclared account %s", account)
}
