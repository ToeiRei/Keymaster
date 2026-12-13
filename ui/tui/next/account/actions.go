// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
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
	var out bytes.Buffer
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		return s.cl.CreateAccountTransfer(ctx, ur, pc, a.Id, client.DefaultTransferTTL, &out)
	}
	run.OpenSingle(c, i18n.Text("account.transfer.running", a.String()), a.String(), op, func(res run.Result) tea.Cmd {
		switch {
		case res.Cancelled:
			clear(out.Bytes())
			message.Open(c, message.Warning, i18n.Text("deploy.op_cancelled"), nil)
		case res.Err != nil:
			clear(out.Bytes())
			message.Open(c, message.Error, i18n.Text("account.transfer.failed", res.Err), nil)
		default:
			s.showTransferKey(c, a, out.Bytes())
		}
		return changed(c)
	})
	return nil
}

// showTransferKey shows the private key of a transfer until the user closes
// it; then it is wiped.
func (s *store) showTransferKey(c *kit.Ctx, a client.Account, privateKey []byte) {
	copyKey := key.NewBinding(key.WithKeys("c"), key.WithHelp("c", i18n.T("account.transfer.copy")))
	f := form.New[struct{}](
		form.NewLabel(i18n.Text("account.transfer.key", a.String(), string(privateKey))),
		form.Row(
			form.NewButton(i18n.Text("account.transfer.copy"), func(c *kit.Ctx) tea.Cmd {
				if err := s.copy(string(privateKey)); err != nil {
					message.Open(c, message.Error, i18n.Text("account.transfer.copy_failed", err), nil)
				} else {
					message.Open(c, message.Info, i18n.Text("account.transfer.copied"), nil)
				}
				return nil
			}, copyKey),
			form.NewButton(i18n.Text("account.transfer.save"), func(c *kit.Ctx) tea.Cmd { saveTransferKey(c, privateKey); return nil }),
			form.NewButton(i18n.Text("popup.ok"), form.Do(form.Submit), keys.Close()),
		),
	)
	f.WindowTitle(i18n.Text("account.btn_transfer")).
		OnSubmit(func(c *kit.Ctx, _ struct{}, _ error) tea.Cmd {
			clear(privateKey)
			c.Close()
			return nil
		})
	c.Open(f)
}

type keyPath struct {
	Path string `form:"path"`
}

func saveTransferKey(c *kit.Ctx, privateKey []byte) {
	f := form.New[keyPath](
		form.NewText("path", i18n.Text("account.transfer.path")).Required(),
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("crud.btn_save"), form.Do(form.Submit), keys.Save()),
		),
	)
	f.Compact().
		OnCancel(func(fc *kit.Ctx) tea.Cmd { fc.Close(); return nil }).
		OnSubmit(func(fc *kit.Ctx, in keyPath, err error) tea.Cmd {
			path := strings.TrimSpace(in.Path)
			if err == nil {
				err = writeKeyFile(path, privateKey)
			}
			if err != nil {
				message.Open(fc, message.Error, i18n.Text("account.transfer.save_failed", err), nil)
				return nil
			}
			fc.Close()
			message.Open(c, message.Success, i18n.Text("account.transfer.saved", path), nil)
			return nil
		})
	c.Open(f)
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
