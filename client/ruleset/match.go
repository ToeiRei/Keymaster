// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ruleset

import (
	"fmt"
	"slices"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// MatchedKeys counts the unexpired keys r names, as deploys see them.
func MatchedKeys(pks []client.PublicKey, r client.Rule, now time.Time) int {
	n := 0
	for _, k := range pks {
		if !client.Expired(k.ExpiresAt, now) && r.MatchesKey(k) {
			n++
		}
	}
	return n
}

// MatchedAccounts counts the active accounts r names.
func MatchedAccounts(accounts []client.Account, r client.Rule) int {
	n := 0
	for _, a := range accounts {
		if a.IsActive && r.MatchesAccount(a.Id, a.Tags) {
			n++
		}
	}
	return n
}

// KeyText names the key side of r: all keys, a tag or the key.
func KeyText(r client.Rule, pks []client.PublicKey) string {
	switch {
	case r.AllKeys():
		return i18n.T("rules.all_keys")
	case r.PublicKeyTag != "":
		return i18n.T("rules.tag", r.PublicKeyTag)
	}
	if i := slices.IndexFunc(pks, func(k client.PublicKey) bool { return k.Id == r.PublicKeyId }); i >= 0 {
		return pks[i].String()
	}
	return fmt.Sprintf("#%d", r.PublicKeyId)
}

// AccountText names the account side of r: all accounts, a tag or the
// account.
func AccountText(r client.Rule, accounts []client.Account) string {
	switch {
	case r.AllAccounts():
		return i18n.T("rules.all_accounts")
	case r.AccountTag != "":
		return i18n.T("rules.tag", r.AccountTag)
	}
	if i := slices.IndexFunc(accounts, func(a client.Account) bool { return a.Id == r.AccountId }); i >= 0 {
		return accounts[i].String()
	}
	return fmt.Sprintf("#%d", r.AccountId)
}
