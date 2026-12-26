// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"fmt"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// RotateKeyTypes are the key types RotateAccountKey can switch to, default
// first; "" keeps the current one.
var RotateKeyTypes = []string{"", "ed25519", "ecdsa-p384", "ecdsa-p256", "rsa", "mldsa44-ed25519"}

// SecretValues are the values of a stored secret by key; empty for nil.
func SecretValues(s connector.Secret) map[string]string {
	values := map[string]string{}
	if s != nil {
		for _, f := range s.Fields() {
			values[f.Key] = f.Value
		}
	}
	return values
}

// SecretTemplate fills a connector's secret fields (ConnectorSecretFields)
// with current values where it declares them: a field the connector added
// keeps its default, a value it no longer declares is dropped. Sensitive
// fields stay empty, see [EditAccount].
func SecretTemplate(fields []SecretField, current map[string]string) map[string]string {
	values := make(map[string]string, len(fields))
	for _, f := range fields {
		values[f.Key] = f.Value
		if v, ok := current[f.Key]; ok && !f.Sensitive {
			values[f.Key] = v
		}
	}
	return values
}

// SecretKept tells whether an editor's empty sensitive field f keeps a
// stored value from current.
func SecretKept(f SecretField, current map[string]string) bool {
	return f.Sensitive && current[f.Key] != ""
}

// NameAccounts names accounts in a sentence: the account, or how many.
func NameAccounts(accounts []Account) string {
	if len(accounts) == 1 {
		return accounts[0].String()
	}
	return fmt.Sprintf("%d %s", len(accounts), i18n.T("account.entity_plural"))
}

// HostInfoLines are host facts as "label: value" lines.
func HostInfoLines(info []HostInfo) []string {
	lines := make([]string, len(info))
	for i, h := range info {
		lines[i] = i18n.T("account.form.host_info_line", h.Label, h.Value)
	}
	return lines
}

// PickAccounts are the accounts a deploy or verify covers: the dirty ones,
// or all of them with everything, narrowed to those with every tag in tags.
func PickAccounts(all, dirty []Account, everything bool, tags []string) []Account {
	accounts := dirty
	if everything {
		accounts = all
	}
	if len(tags) == 0 {
		return accounts
	}
	var tagged []Account
	for _, a := range accounts {
		if HasTags(a.Tags, tags) {
			tagged = append(tagged, a)
		}
	}
	return tagged
}
