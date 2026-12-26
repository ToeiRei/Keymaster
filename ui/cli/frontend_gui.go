// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nogui

package cli

import (
	"context"
	"strings"

	"github.com/toeirei/keymaster/v2/ui/gui"
)

// guiBuilt reports the GUI in this build (the nogui tag drops it).
const guiBuilt = true

// guiAvailable reports why the GUI cannot open a window here, before the
// database is opened.
func guiAvailable() error { return gui.Available() }

// runGUIFrontend runs the GUI. Console logging stays on: the GUI does not
// draw in the terminal.
func runGUIFrontend(ctx context.Context, f frontendRun) error {
	save := func(g gui.Prefs) error {
		p := f.Prefs
		p.Language, p.GUITheme, p.Activity = g.Language, g.Theme, g.Activity
		p.GUIBackground, p.GUIName, p.GUIAvatar, p.GUIHiddenHints, p.GUIUnlocked = g.Background, g.Person.Name, g.Person.Picture, g.HiddenHints, g.Unlocked
		p.GUISound, p.GUISidebar = "", ""
		if g.Sound {
			p.GUISound = "on"
		}
		if g.NarrowNav {
			p.GUISidebar = "narrow"
		}
		if g.OpenNav {
			p.GUISidebar += " open"
		}
		return f.SavePrefs(p)
	}
	prefs := gui.Prefs{f.Prefs.Language, f.Prefs.GUITheme, f.Prefs.Activity, f.Prefs.GUIBackground,
		gui.Person{Name: f.Prefs.GUIName, Picture: f.Prefs.GUIAvatar}, f.Prefs.GUIHiddenHints, f.Prefs.GUIUnlocked, f.Prefs.GUISound == "on", strings.Contains(f.Prefs.GUISidebar, "narrow"), strings.Contains(f.Prefs.GUISidebar, "open")}
	open := func(profile string) (gui.Opened, error) {
		o, err := f.Open(profile)
		return gui.Opened(o), err
	}
	return gui.Run(ctx, gui.Options{f.Client, f.Test, f.Version, f.Database, f.Profile, prefs, save, f.Window, f.SaveWindow, open,
		f.Migrate, guiProfileStore(f.Profiles), f.ConfigFile, f.LogFile, f.Restart})
}

// pickProfileGUI asks for the start profile in a window; "" if the user
// closed it.
func pickProfileGUI(ctx context.Context, choices []profileChoice, prefs uiPrefs) (string, error) {
	cs := make([]gui.ProfileChoice, len(choices))
	for i, c := range choices {
		cs[i] = gui.ProfileChoice(c)
	}
	return gui.PickProfile(ctx, cs, prefs.GUITheme)
}

// guiProfileStore adapts the profile operations to the GUI's store.
func guiProfileStore(ops profileOps) *gui.ProfileStore {
	return &gui.ProfileStore{
		Types: ops.Types,
		List: func() ([]gui.Profile, error) {
			ps, err := ops.List()
			out := make([]gui.Profile, len(ps))
			for i, p := range ps {
				out[i] = gui.Profile(p)
			}
			return out, err
		},
		Put:        func(old string, p gui.Profile) error { return ops.Put(old, profileEntry(p)) },
		Delete:     ops.Delete,
		SetDefault: ops.SetDefault,
	}
}
