// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"fmt"
	"io"
	"strings"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/keyfile"
	"golang.org/x/crypto/ssh"
)

// ErrTransferRefused is what a [Handover] answers when the user does not
// take the key; CreateAccountTransfer then removes it again.
var ErrTransferRefused = api.ErrTransferRefused

// Handover is a writer for CreateAccountTransfer that offers the key to the
// user through Requester until they are done: copy it, save it to a new
// file, or both. Leaving without either asks first. The key itself is never
// shown, only its type and fingerprint.
type Handover struct {
	Requester UserRequester
	Account   Account
	// Copy puts the key on the clipboard; nil offers no copying.
	Copy func(key string) error
}

// *[Handover] implements [io.Writer].
var _ io.Writer = (*Handover)(nil)

type handoverAction int

const (
	copyKey handoverAction = iota
	saveKey
	doneKey
)

func (a handoverAction) label() fmt.Stringer {
	switch a {
	case copyKey:
		return i18n.Text("account.transfer.btn_copy")
	case saveKey:
		return i18n.Text("account.transfer.save")
	}
	return i18n.Text("account.transfer.btn_done")
}

func (h *Handover) Write(p []byte) (int, error) {
	if err := h.offer(string(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (h *Handover) offer(key string) error {
	actions := []handoverAction{saveKey, doneKey}
	if h.Copy != nil {
		actions = append([]handoverAction{copyKey}, actions...)
	}
	labels := make([]fmt.Stringer, len(actions))
	for i, a := range actions {
		labels[i] = a.label()
	}
	status, kept := "", false
	for {
		prompt := i18n.T("account.transfer.handover", h.Account.String()) + describe(key)
		if status != "" {
			prompt += "\n\n" + status
		}
		i := h.Requester.RequestChoice(i18n.RawText(prompt), labels)
		if i < 0 || i >= len(actions) {
			return ErrTransferRefused
		}
		switch actions[i] {
		case copyKey:
			if err := h.Copy(key); err != nil {
				status = i18n.T("account.transfer.copy_failed", err)
			} else {
				status, kept = i18n.T("account.transfer.copied"), true
			}
		case saveKey:
			path := strings.TrimSpace(h.Requester.RequestText(i18n.Text("account.transfer.path")))
			if path == "" {
				continue
			}
			if err := keyfile.Write(path, []byte(key)); err != nil {
				status = i18n.T("account.transfer.save_failed", err)
			} else {
				status, kept = i18n.T("account.transfer.saved", path), true
			}
		case doneKey:
			if kept || h.leaveAnyway() {
				return nil
			}
		}
	}
}

// describe tells which private key it is, without the key.
func describe(key string) string {
	signer, err := ssh.ParsePrivateKey([]byte(key))
	if err != nil {
		return ""
	}
	pub := signer.PublicKey()
	return "\n" + i18n.T("account.transfer.key", pub.Type(), ssh.FingerprintSHA256(pub))
}

func (h *Handover) leaveAnyway() bool {
	return h.Requester.RequestChoice(i18n.Text("account.transfer.close_unsaved"), []fmt.Stringer{
		i18n.Text("onboarding.btn_back"),
		i18n.Text("account.transfer.btn_deactivate"),
	}) == 1
}
