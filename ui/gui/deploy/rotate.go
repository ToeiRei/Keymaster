// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// strengths are the names of the types of keys and what it takes to break one
// with the computers of today, as a power of two. That is not the length of
// the key: 3072 bits of RSA are as strong as 256 of Ed25519.
var strengths = map[string]struct {
	name string
	bits int
}{
	"ed25519":         {"Ed25519", 128},
	"ecdsa-p384":      {"ECDSA P-384", 192},
	"ecdsa-p256":      {"ECDSA P-256", 128},
	"rsa":             {"RSA 3072", 128},
	"mldsa44-ed25519": {"ML-DSA-44 + Ed25519", 128},
}

// keyChoice explains the type t of [client.RotateKeyTypes].
func keyChoice(t string) kit.Choice {
	if t == "" {
		return kit.Choice{Label: i18n.T("account.rotate.keep_type"), Hint: i18n.T("gui.rotate.keep")}
	}
	k, ok := strengths[t]
	if !ok {
		return kit.Choice{Label: t}
	}
	c := kit.Choice{Label: k.name, Hint: i18n.T("gui.rotate." + strings.ReplaceAll(t, "-", "_")), Note: i18n.T("gui.rotate.bits", k.bits), Tip: i18n.T("gui.rotate.bits_tip", k.bits)}
	switch t {
	case "ed25519":
		c.Badge, c.Tone = i18n.T("gui.rotate.recommended"), kit.ToneGood
	case "mldsa44-ed25519":
		c.Badge, c.Tone = i18n.T("gui.rotate.quantum"), kit.ToneNone
	}
	return c
}

// Rotate asks for the type of the new system key, then rotates it on every
// account, one after another; onDone runs once the run is closed.
func Rotate(w *gg.Window, cl client.Client, accounts []client.Account, onDone func(*gg.Window)) {
	choices := make([]kit.Choice, len(client.RotateKeyTypes))
	for i, t := range client.RotateKeyTypes {
		choices[i] = keyChoice(t)
	}
	name := client.NameAccounts(accounts)
	if len(accounts) == 1 {
		name = accounts[0].Address()
	}
	kit.ChooseFrom(w, i18n.T("account.btn_rotate"), i18n.T("gui.rotate.body", name), i18n.T("gui.rotate.foot"), choices, func(w *gg.Window, i int) {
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
