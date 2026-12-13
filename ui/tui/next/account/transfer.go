// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/next/run"
)

// errRefused is the handover's answer when the user does not take the key.
var errRefused = errors.New("transfer key not taken")

// confirmTransfer asks before handing an account to another instance: a
// temporary key is installed and the account deactivated.
func (s *store) confirmTransfer(c *kit.Ctx, r record) tea.Cmd {
	a := r.account
	choice.Open(c, i18n.Text("account.transfer.confirm", a.String()),
		keep(),
		choice.Choice{Label: i18n.Text("account.transfer.start"), Do: func() tea.Cmd { return s.transfer(c, a) }},
	)
	return nil
}

func (s *store) transfer(c *kit.Ctx, a client.Account) tea.Cmd {
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		h := &handover{ur, a, s.copy}
		return s.cl.CreateAccountTransfer(ctx, ur, pc, a.Id, client.DefaultTransferTTL, h)
	}
	run.OpenSingle(c, i18n.Text("account.transfer.running", a.String()), a.String(), op, func(res run.Result) tea.Cmd {
		switch {
		case errors.Is(res.Err, errRefused):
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

// handover is where the client writes the transfer key, after installing it
// and before deactivating the account. It holds the transfer until the user
// has taken the key; refusing it makes the client remove the key again.
type handover struct {
	ur      client.UserRequester
	account client.Account
	copy    func(string) error
}

func (h *handover) Write(p []byte) (int, error) {
	if err := h.offer(string(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// offer shows the key until the user is done with it; copying or saving
// does not end it, so both can be done.
func (h *handover) offer(key string) error {
	actions := []fmt.Stringer{
		i18n.Text("account.transfer.copy"),
		i18n.Text("account.transfer.save"),
		i18n.Text("account.transfer.btn_done"),
	}
	status, kept := "", false
	for {
		prompt := i18n.T("account.transfer.handover", h.account.String(), key)
		if status != "" {
			prompt += "\n\n" + status
		}
		switch h.ur.RequestChoice(i18n.RawText(prompt), actions) {
		case 0:
			if err := h.copy(key); err != nil {
				status = i18n.T("account.transfer.copy_failed", err)
			} else {
				status, kept = i18n.T("account.transfer.copied"), true
			}
		case 1:
			path := strings.TrimSpace(h.ur.RequestText(i18n.Text("account.transfer.path")))
			if path == "" {
				continue
			}
			if err := writeKeyFile(path, []byte(key)); err != nil {
				status = i18n.T("account.transfer.save_failed", err)
			} else {
				status, kept = i18n.T("account.transfer.saved", path), true
			}
		case 2:
			if kept || h.deactivateAnyway() {
				return nil
			}
		default:
			return errRefused
		}
	}
}

func (h *handover) deactivateAnyway() bool {
	answer := h.ur.RequestChoice(i18n.Text("account.transfer.close_unsaved"), []fmt.Stringer{
		i18n.Text("onboarding.btn_back"),
		i18n.Text("account.transfer.btn_deactivate"),
	})
	return answer == 1
}

// writeKeyFile writes a new file readable by the owner only; it never
// overwrites one and removes what it could not write completely.
func writeKeyFile(path string, privateKey []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(privateKey)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr == nil && closeErr == nil {
		return nil
	}
	if err := os.Remove(path); err != nil {
		return errors.Join(writeErr, closeErr, fmt.Errorf("could not remove incomplete key file: %w", err))
	}
	return errors.Join(writeErr, closeErr)
}
