// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
	"github.com/toeirei/keymaster/v2/ui/tui/next/run"
)

// keep is the harmless answer of a confirmation.
func keep() choice.Choice {
	return choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, ClickOutside: true}
}

// confirmDecommission asks before deleting an account: Keymaster's key and
// header are removed from the host first.
func (s *store) confirmDecommission(c *kit.Ctx, r record) tea.Cmd {
	a := r.account
	choice.Open(c, i18n.Text("account.decommission.confirm", a.String()),
		keep(),
		choice.Choice{Label: i18n.Text("account.decommission.btn_delete"), Do: func() tea.Cmd { return s.decommission(c, a) }},
	)
	return nil
}

func (s *store) decommission(c *kit.Ctx, a client.Account) tea.Cmd {
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		return s.cl.DecommissionAccount(ctx, ur, pc, a.Id, false)
	}
	run.OpenSingle(c, i18n.Text("account.decommission.running", a.String()), a.String(), op, func(res run.Result) tea.Cmd {
		switch {
		case res.Cancelled:
			message.Open(c, message.Warning, i18n.Text("deploy.op_cancelled"), nil)
		case res.Err != nil:
			s.offerDeleteAnyway(c, a, res.Err)
			return nil
		}
		return changed(c)
	})
	return nil
}

// offerDeleteAnyway deletes the account without cleaning up its host, if the
// user wants to.
func (s *store) offerDeleteAnyway(c *kit.Ctx, a client.Account, err error) {
	deleteAnyway := func() tea.Cmd {
		work := func(ctx context.Context, _ progress.Report) error { return s.cl.DeleteAccounts(ctx, a.Id) }
		progress.New(progress.Spinner, i18n.Text("crud.deleting", i18n.Text("account.entity_singular")), work).
			Open(c, func(err error) tea.Cmd {
				if err != nil {
					message.Open(c, message.Error, i18n.Text("crud.error_deleting", i18n.Text("account.entity_singular"), err.Error()), nil)
				}
				return changed(c)
			})
		return nil
	}
	choice.Open(c, i18n.Text("account.decommission.failed", a.String(), err),
		keep(),
		choice.Choice{Label: i18n.Text("account.decommission.btn_anyway"), Do: deleteAnyway},
	)
}
