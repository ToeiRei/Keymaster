// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/choicepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
)

// confirmDelete asks before deleting an account. Deleting a host retreats from
// it: Keymaster's key and header are removed from the target first. reload
// runs once the account is gone.
func confirmDelete(c client.Client, account client.Account, reload tea.Cmd) tea.Cmd {
	return choicepopup.Open(
		i18n.Text("account.decommission.confirm", account.String()),
		choicepopup.Choices{
			{Name: i18n.Text("crud.btn_cancel"), KeyBindings: keys.KeyBindingList{keys.Cancel()}},
			{Name: i18n.Text("account.decommission.btn_delete"), Cmd: func() tea.Msg {
				return decommission(c, account, reload)()
			}},
		},
	)
}

// decommission removes Keymaster from the target and deletes the account. If
// the target cannot be cleaned up, the user may delete the account anyway.
func decommission(c client.Client, account client.Account, reload tea.Cmd) tea.Cmd {
	return deploy.RunSingle(
		context.Background(),
		i18n.Text("account.decommission.running", account.String()),
		func(ctx context.Context, requester client.UserRequester, progress chan<- client.ProgressAccount) error {
			return c.DecommissionAccount(ctx, requester, progress, account.Id, false)
		},
		func(err error, cancelled bool) tea.Cmd {
			switch {
			case cancelled:
				return messagepopup.Open(messagepopup.Warning, i18n.Text("deploy.op_cancelled"), reload)
			case err != nil:
				return decommissionFailed(c, account, err, reload)
			}
			return reload
		},
	)
}

// decommissionFailed offers to delete the account without cleaning up its target.
func decommissionFailed(c client.Client, account client.Account, err error, reload tea.Cmd) tea.Cmd {
	return choicepopup.Open(
		i18n.Text("account.decommission.failed", account.String(), err),
		choicepopup.Choices{
			{Name: i18n.Text("crud.btn_cancel"), Cmd: reload, KeyBindings: keys.KeyBindingList{keys.Cancel()}},
			{Name: i18n.Text("account.decommission.btn_anyway"), Cmd: func() tea.Msg {
				return deleteAnyway(c, account, reload)()
			}},
		},
	)
}

// deleteAnyway deletes the account from the database without touching its target.
func deleteAnyway(c client.Client, account client.Account, reload tea.Cmd) tea.Cmd {
	return deploy.RunSingle(
		context.Background(),
		i18n.Text("crud.deleting", i18n.Text("account.entity_singular")),
		func(ctx context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount) error {
			return c.DeleteAccounts(ctx, account.Id)
		},
		func(err error, _ bool) tea.Cmd {
			if err != nil {
				return messagepopup.Open(messagepopup.Error, i18n.Text("crud.error_deleting", i18n.Text("account.entity_singular"), err.Error()), reload)
			}
			return reload
		},
	)
}
