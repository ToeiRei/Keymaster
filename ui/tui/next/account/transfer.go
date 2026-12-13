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
	"github.com/toeirei/keymaster/v2/ui/tui/next/run"
)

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

// spool receives the transfer key: in memory, and synced to a temporary file
// before the client deactivates the account, so a crash cannot lose it.
type spool struct {
	file *os.File
	key  bytes.Buffer
}

func newSpool(a client.Account) (*spool, error) {
	f, err := os.CreateTemp("", fmt.Sprintf("keymaster-transfer-%d-*.key", a.Id))
	if err != nil {
		return nil, err
	}
	return &spool{file: f}, nil
}

func (sp *spool) Write(p []byte) (int, error) {
	if _, err := sp.file.Write(p); err != nil {
		return 0, err
	}
	if err := sp.file.Sync(); err != nil {
		return 0, err
	}
	return sp.key.Write(p)
}

func (sp *spool) path() string { return sp.file.Name() }

// discard wipes the key and deletes the temporary file.
func (sp *spool) discard() error {
	clear(sp.key.Bytes())
	_ = sp.file.Close()
	return os.Remove(sp.path())
}

func (s *store) transfer(c *kit.Ctx, a client.Account) tea.Cmd {
	sp, err := newSpool(a)
	if err != nil {
		message.Open(c, message.Error, i18n.Text("account.transfer.spool_failed", err), nil)
		return nil
	}
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		return s.cl.CreateAccountTransfer(ctx, ur, pc, a.Id, client.DefaultTransferTTL, sp)
	}
	run.OpenSingle(c, i18n.Text("account.transfer.running", a.String()), a.String(), op, func(res run.Result) tea.Cmd {
		switch {
		case res.Cancelled:
			discard(c, sp)
			message.Open(c, message.Warning, i18n.Text("deploy.op_cancelled"), nil)
		case res.Err != nil:
			discard(c, sp)
			message.Open(c, message.Error, i18n.Text("account.transfer.failed", res.Err), nil)
		default:
			_ = sp.file.Close()
			s.showTransferKey(c, a, sp)
		}
		return changed(c)
	})
	return nil
}

// discard drops the key; a temporary file that stays is reported.
func discard(c *kit.Ctx, sp *spool) {
	if err := sp.discard(); err != nil && !errors.Is(err, os.ErrNotExist) {
		message.Open(c, message.Error, i18n.Text("account.transfer.discard_failed", sp.path(), err), nil)
	}
}

// showTransferKey shows the key until the user closes it. Closing without
// having copied or saved it asks first; then the key and its temporary file
// are gone.
func (s *store) showTransferKey(c *kit.Ctx, a client.Account, sp *spool) {
	kept := false
	copyKey := key.NewBinding(key.WithKeys("c"), key.WithHelp("c", i18n.T("account.transfer.copy")))
	copyPressed := func(c *kit.Ctx) tea.Cmd {
		if err := s.copy(sp.key.String()); err != nil {
			message.Open(c, message.Error, i18n.Text("account.transfer.copy_failed", err), nil)
			return nil
		}
		kept = true
		message.Open(c, message.Info, i18n.Text("account.transfer.copied"), nil)
		return nil
	}
	savePressed := func(c *kit.Ctx) tea.Cmd {
		saveTransferKey(c, sp.key.Bytes(), func() { kept = true })
		return nil
	}
	f := form.New[struct{}](
		form.NewLabel(i18n.Text("account.transfer.key", a.String(), sp.key.String())),
		form.NewLabel(i18n.Text("account.transfer.spooled", sp.path())),
		form.Row(
			form.NewButton(i18n.Text("account.transfer.copy"), copyPressed, copyKey),
			form.NewButton(i18n.Text("account.transfer.save"), savePressed),
			form.NewButton(i18n.Text("popup.ok"), form.Do(form.Submit), keys.Close()),
		),
	)
	f.WindowTitle(i18n.Text("account.btn_transfer")).
		OnSubmit(func(fc *kit.Ctx, _ struct{}, _ error) tea.Cmd {
			closeKey := func() tea.Cmd {
				fc.Close()
				discard(c, sp)
				return nil
			}
			if kept {
				return closeKey()
			}
			choice.Open(fc, i18n.Text("account.transfer.close_unsaved"),
				keep(),
				choice.Choice{Label: i18n.Text("account.transfer.btn_discard"), Do: closeKey},
			)
			return nil
		})
	c.Open(f)
}

type keyPath struct {
	Path string `form:"path"`
}

// saveTransferKey asks for a path and writes the key there; saved runs
// after it was written.
func saveTransferKey(c *kit.Ctx, privateKey []byte, saved func()) {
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
			saved()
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
