// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package deploy runs deploys and verifies in the operation dialog.
package deploy

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// Kind is what a run does to the accounts.
type Kind int

const (
	// Deploy writes the keys the accounts should have.
	Deploy Kind = iota
	// Verify compares the keys on the hosts with the expected ones.
	Verify
)

func (k Kind) runTitle() string {
	if k == Verify {
		return "deploy.op_title_verify"
	}
	return "deploy.op_title_deploy"
}

func (k Kind) op(cl client.Client) client.Operation {
	if k == Verify {
		return cl.VerifyAccounts
	}
	return cl.DeployAccounts
}

// Run deploys to or verifies accounts in the operation dialog, grouped by
// dirty, their state before the run; onDone runs once it is closed.
func Run(w *gg.Window, kind Kind, cl client.Client, accounts []client.Account, dirty func(client.AccountId) bool, onDone func(*gg.Window)) {
	run.Open(w, i18n.T(kind.runTitle()), kind.op(cl), accounts, func(w *gg.Window, _ run.Result) {
		if onDone != nil {
			onDone(w)
		}
	}, run.ByDirty(dirty))
}
