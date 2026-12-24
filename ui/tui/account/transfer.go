// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/run"
)

// confirmTransfer asks before handing an account to another instance.
func (s *store) confirmTransfer(c *kit.Ctx, r record) tea.Cmd {
	a := r.account
	choice.Open(c, i18n.Text("account.transfer.prepare", a.String()),
		keep(),
		choice.Choice{Label: i18n.Text("account.transfer.start"), Do: func() tea.Cmd { return s.transfer(c, a) }},
	)
	return nil
}

func (s *store) transfer(c *kit.Ctx, a client.Account) tea.Cmd {
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		h := &client.Handover{ur, a, copyKey()}
		return s.cl.CreateAccountTransfer(ctx, ur, pc, a.Id, client.DefaultTransferTTL, h)
	}
	run.OpenSingle(c, i18n.Text("account.transfer.running", a.String()), a.String(), op, func(res run.Result) tea.Cmd {
		switch {
		case errors.Is(res.Err, client.ErrTransferRefused):
			message.Open(c, message.Warning, i18n.Text("account.transfer.refused"), nil)
		case res.Cancelled:
			message.Open(c, message.Warning, i18n.Text("deploy.op_cancelled"), nil)
		case res.Err != nil:
			message.Open(c, message.Error, i18n.Text("account.transfer.failed", res.Err), nil)
		default:
			message.Open(c, message.Success, i18n.Text("account.transfer.done", a.String()), nil)
		}
		return changed(c)
	})
	return nil
}

// copyKey copies with the system clipboard, nil without one.
func copyKey() func(string) error {
	if clipboard.Unsupported {
		return nil
	}
	return clipboard.WriteAll
}
