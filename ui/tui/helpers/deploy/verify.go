// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
)

func VerifyAll(ctx context.Context, c client.Client) tea.Cmd {
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "deploy.op_list_accounts_failed"), nil)
	}

	return Verify(ctx, c, accounts...)
}

func VerifyDirty(ctx context.Context, c client.Client) tea.Cmd {
	accounts, err := c.ListAccountsDirty(ctx)
	if err != nil {
		return messagepopup.Open(messagepopup.Error, i18n.WrapError(err, "deploy.op_list_accounts_failed"), nil)
	}

	return Verify(ctx, c, accounts...)
}

func Verify(ctx context.Context, c client.Client, accounts ...client.Account) tea.Cmd {
	return runInteractive(ctx, i18n.Text("deploy.op_title_verify"), i18n.Text("deploy.op_noun_verify"), c.VerifyAccounts, accounts...)
}
