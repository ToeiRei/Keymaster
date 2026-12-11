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

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/deploy"
	"github.com/toeirei/keymaster/v2/ui/tui/helpers/form"
	formelement "github.com/toeirei/keymaster/v2/ui/tui/helpers/form/element"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/choicepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/formpopup"
	"github.com/toeirei/keymaster/v2/ui/tui/popups/messagepopup"
	"github.com/toeirei/keymaster/v2/ui/tui/util/keys"
)

var writeTransferClipboard = clipboard.WriteAll

func confirmTransfer(c client.Client, account client.Account, reload tea.Cmd) tea.Cmd {
	return choicepopup.Open(i18n.Text("account.transfer.confirm", account.String()), choicepopup.Choices{
		{Name: i18n.Text("crud.btn_cancel"), KeyBindings: keys.KeyBindingList{keys.Cancel()}},
		{Name: i18n.Text("account.transfer.start"), Cmd: func() tea.Msg {
			return prepareTransfer(c, account, reload)()
		}},
	})
}

func prepareTransfer(c client.Client, account client.Account, reload tea.Cmd) tea.Cmd {
	var output bytes.Buffer
	return deploy.RunSingle(context.Background(), i18n.Text("account.transfer.running", account.String()),
		func(ctx context.Context, requester client.UserRequester, progress chan<- client.ProgressAccount) error {
			return c.CreateAccountTransfer(ctx, requester, progress, account.Id, client.DefaultTransferTTL, &output)
		},
		func(err error, cancelled bool) tea.Cmd {
			if err != nil {
				clear(output.Bytes())
				if cancelled {
					return messagepopup.Open(messagepopup.Warning, i18n.Text("deploy.op_cancelled"), reload)
				}
				return messagepopup.Open(messagepopup.Error, i18n.Text("account.transfer.failed", err), reload)
			}
			return showTransferKey(account, output.Bytes(), reload)
		},
	)
}

func showTransferKey(account client.Account, privateKey []byte, reload tea.Cmd) tea.Cmd {
	return formpopup.Open(newTransferKeyForm(account, privateKey, reload))
}

func newTransferKeyForm(account client.Account, privateKey []byte, reload tea.Cmd) form.Form[struct{}] {
	closeKey := func() tea.Cmd {
		clear(privateKey)
		return reload
	}
	return form.New(
		form.WithRowItem[struct{}]("_message", formelement.NewLabel(i18n.Text("account.transfer.key", account.String(), string(privateKey)))),
		form.WithRowItem[struct{}]("_copy", formelement.NewButton(i18n.Text("account.transfer.copy"),
			formelement.WithButtonGlobalKeyBindings(key.NewBinding(key.WithKeys("c"), key.WithHelp("c", i18n.T("account.transfer.copy")))),
			formelement.WithButtonAction(func() (tea.Cmd, form.Action) {
				if err := writeTransferClipboard(string(privateKey)); err != nil {
					return messagepopup.Open(messagepopup.Error, i18n.Text("account.transfer.copy_failed", err), nil), form.ActionNone
				}
				return messagepopup.Open(messagepopup.Info, i18n.Text("account.transfer.copied"), nil), form.ActionNone
			}))),
		form.WithRowItem[struct{}]("_save", formelement.NewButton(i18n.Text("account.transfer.save"),
			formelement.WithButtonAction(func() (tea.Cmd, form.Action) {
				return saveTransferKeyForm(privateKey), form.ActionNone
			}))),
		form.WithRowItem[struct{}]("_done", formelement.NewButton(i18n.Text("popup.ok"), formelement.WithButtonActionSubmit())),
		form.WithOnSubmit(func(_ struct{}, _ error) (tea.Cmd, bool) { return closeKey(), true }),
		form.WithOnCancel[struct{}](closeKey),
	)
}

type transferPath struct {
	Path string `form:"path"`
}

func saveTransferKeyForm(privateKey []byte) tea.Cmd {
	return formpopup.Open(form.New(
		form.WithRowItem[transferPath]("path", formelement.NewText(i18n.Text("account.transfer.path"), i18n.RawText(""))),
		form.WithRow(
			form.WithItem[transferPath]("_cancel", formelement.NewButton(i18n.Text("crud.btn_cancel"), formelement.WithButtonActionCancel())),
			form.WithItem[transferPath]("_save", formelement.NewButton(i18n.Text("crud.btn_save"), formelement.WithButtonActionSubmit())),
		),
		form.WithOnSubmit(func(in transferPath, err error) (tea.Cmd, bool) {
			if err == nil {
				err = saveTransferKey(strings.TrimSpace(in.Path), privateKey)
			}
			if err != nil {
				return messagepopup.Open(messagepopup.Error, i18n.Text("account.transfer.save_failed", err), nil), false
			}
			return messagepopup.Open(messagepopup.Success, i18n.Text("account.transfer.saved", in.Path), nil), true
		}),
	))
}

func saveTransferKey(path string, privateKey []byte) error {
	if path == "" {
		return errors.New("file path is required")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(privateKey)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		removeErr := os.Remove(path)
		if removeErr != nil {
			removeErr = fmt.Errorf("could not remove incomplete key file: %w", removeErr)
		}
		return errors.Join(writeErr, closeErr, removeErr)
	}
	return nil
}
