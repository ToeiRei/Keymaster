// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"fmt"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// AccountData is what [AddAccount] and [EditAccount] store about an account.
type AccountData struct {
	Username, Host string
	Port           int
	Description    string
	Connector      string
	// Secret is keyed by [SecretField.Key].
	Secret map[string]string
	Tags   []string
}

// RotateKeyTypes are the key types RotateAccountKey can switch to, default
// first; "" keeps the current one.
var RotateKeyTypes = []string{"", "ed25519", "ecdsa-p384", "ecdsa-p256", "rsa", "mldsa44-ed25519"}

// AddAccount creates the account with its tags in one transaction: all of
// it or nothing.
func AddAccount(ctx context.Context, cl Client, d AccountData) (Account, error) {
	var a Account
	err := cl.WithTransaction(ctx, func(ctx context.Context, cl Client) error {
		var err error
		if a, err = cl.CreateAccount(ctx, d.Username, d.Host, d.Port, d.Description, d.Connector, d.Secret); err != nil {
			return err
		}
		if len(d.Tags) > 0 {
			return cl.SetAccountTags(ctx, a.Id, d.Tags)
		}
		return nil
	})
	return a, err
}

// EditAccount updates the account and replaces its tags in one transaction.
func EditAccount(ctx context.Context, cl Client, id AccountId, d AccountData) (Account, error) {
	var a Account
	err := cl.WithTransaction(ctx, func(ctx context.Context, cl Client) error {
		var err error
		if a, err = cl.UpdateAccount(ctx, id, d.Username, d.Host, d.Port, d.Description, d.Connector, d.Secret); err != nil {
			return err
		}
		return cl.SetAccountTags(ctx, id, d.Tags)
	})
	return a, err
}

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
// keeps its default, a value it no longer declares is dropped.
func SecretTemplate(fields []SecretField, current map[string]string) map[string]string {
	values := make(map[string]string, len(fields))
	for _, f := range fields {
		values[f.Key] = f.Value
		if v, ok := current[f.Key]; ok {
			values[f.Key] = v
		}
	}
	return values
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
