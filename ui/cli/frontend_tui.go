// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !notui

package cli

import (
	"context"

	"github.com/toeirei/keymaster/v2/ui/tui"
)

// tuiBuilt reports the TUI in this build (the notui tag drops it).
const tuiBuilt = true

// runTUIFrontend runs the TUI with terminal logging off.
func runTUIFrontend(ctx context.Context, f frontendRun) error {
	save := func(t tui.Prefs) error {
		p := f.Prefs
		p.Language, p.Theme, p.Activity = t.Language, t.Theme, t.Activity
		return f.SavePrefs(p)
	}
	return runTUI(ctx, sessionFromContext(ctx), func() error {
		return tui.Run(ctx, tui.Options{f.Client, f.Test, f.Version, f.Database, f.Profile, tuiPrefs(f.Prefs), save,
			f.Migrate, tuiProfileStore(f.Profiles), f.ConfigFile, f.LogFile})
	})
}

// pickProfileFrontend asks for the start profile in the TUI; "" if the user
// quit the picker.
func pickProfileFrontend(ctx context.Context, choices []profileChoice, prefs uiPrefs) (string, error) {
	cs := make([]tui.ProfileChoice, len(choices))
	for i, c := range choices {
		cs[i] = tui.ProfileChoice(c)
	}
	return tui.PickProfile(ctx, cs, tuiPrefs(prefs))
}

// tuiPrefs are the settings the TUI shows.
func tuiPrefs(p uiPrefs) tui.Prefs { return tui.Prefs{p.Language, p.Theme, p.Activity} }

// tuiProfileStore adapts the profile operations to the TUI's store.
func tuiProfileStore(ops profileOps) *tui.ProfileStore {
	return &tui.ProfileStore{
		Types: ops.Types,
		List: func() ([]tui.Profile, error) {
			ps, err := ops.List()
			out := make([]tui.Profile, len(ps))
			for i, p := range ps {
				out[i] = tui.Profile(p)
			}
			return out, err
		},
		Put:        func(old string, p tui.Profile) error { return ops.Put(old, profileEntry(p)) },
		Delete:     ops.Delete,
		SetDefault: ops.SetDefault,
	}
}
