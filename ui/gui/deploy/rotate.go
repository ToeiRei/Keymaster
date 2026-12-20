// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// Rotate asks for the type of the new system key, then rotates it on every
// account, one after another; onDone runs once the run is closed.
func Rotate(w *gg.Window, cl client.Client, accounts []client.Account, onDone func(*gg.Window)) {
	labels := make([]string, len(client.RotateKeyTypes))
	for i, t := range client.RotateKeyTypes {
		labels[i] = t
		if t == "" {
			labels[i] = i18n.T("account.rotate.keep_type")
		}
	}
	title := i18n.T("account.btn_rotate")
	kit.Choose(w, title, i18n.T("account.rotate.type", client.NameAccounts(accounts)), labels, func(w *gg.Window, i int) {
		keyType := client.RotateKeyTypes[i]
		op := client.Each(func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error {
			return cl.RotateAccountKey(ctx, ur, pc, id, keyType)
		})
		run.Open(w, i18n.T("account.rotate.running"), op, accounts, func(w *gg.Window, _ run.Result) {
			if onDone != nil {
				onDone(w)
			}
		})
	})
}
