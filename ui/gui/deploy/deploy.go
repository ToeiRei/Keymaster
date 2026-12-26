// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package deploy is the way of a deploy or a verify through the whole
// window: choose the accounts, see what differs on their hosts, then go on.
// A deploy never writes anything the user did not see before.
package deploy

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// Kind is what to do with the accounts.
type Kind int

const (
	// Deploy writes the keys the accounts should have.
	Deploy Kind = iota
	// Verify compares the keys on the hosts with the expected ones.
	Verify
)

// Open covers the window with the task, starting with the choice of the
// accounts. onDone runs once the user closed it.
func Open(w *gg.Window, kind Kind, cl client.Client, onDone func(*gg.Window)) {
	f := newFlow(kind, cl, nil, onDone)
	kit.Cover(w, f)
	f.enter(w, choosing)
}

// Run is [Open] for accounts chosen already: it reads their hosts at once.
func Run(w *gg.Window, kind Kind, cl client.Client, accounts []client.Account, onDone func(*gg.Window)) {
	f := newFlow(kind, cl, accounts, onDone)
	kit.Cover(w, f)
	f.compare(w, accounts)
}
