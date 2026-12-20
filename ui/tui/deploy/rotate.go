// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
	"github.com/toeirei/keymaster/v2/ui/tui/run"
)

// RotateTypes are the key types a rotation can switch to; "" keeps the
// current one.
var RotateTypes = []string{"", "ed25519", "ecdsa-p384", "ecdsa-p256", "rsa", "mldsa44-ed25519"}

// Subject names accounts in a sentence: the account, or how many.
func Subject(accounts []client.Account) string {
	if len(accounts) == 1 {
		return accounts[0].String()
	}
	return fmt.Sprintf("%d %s", len(accounts), i18n.T("account.entity_plural"))
}

// Rotate asks for the type of the new system key, then rotates it on every
// account, one after another; done runs afterwards.
func Rotate(c *kit.Ctx, cl client.Client, accounts []client.Account, done func() tea.Cmd) {
	label := func(t string) string {
		if t == "" {
			return i18n.T("account.rotate.keep_type")
		}
		return t
	}
	choose.New(i18n.Text("account.rotate.type", Subject(accounts)), RotateTypes, label).Open(c, func(keyType string) tea.Cmd {
		op := client.Each(func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error {
			return cl.RotateAccountKey(ctx, ur, pc, id, keyType)
		})
		run.Open(c, i18n.Text("account.rotate.running"), op, accounts, func(run.Result) tea.Cmd { return done() })
		return nil
	})
}
