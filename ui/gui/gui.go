// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package gui is Keymaster's graphical frontend, built on go-gui. It talks to
// the client.Client only; the composition root passes settings and callbacks.
package gui

import (
	"context"
	"errors"
	"fmt"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// ErrUnsupported is returned where go-gui has no backend, such as Intel Macs.
var ErrUnsupported = errors.New("the graphical interface is not available on this platform")

// ErrNoDisplay is returned when there is no display to open a window on.
var ErrNoDisplay = errors.New("no display found (DISPLAY and WAYLAND_DISPLAY are unset)")

// Prefs are the settings the GUI shows and saves.
type Prefs struct {
	Language string
	// Theme is a name from [kit.Themes]; "" follows the system.
	Theme    string
	Activity client.AuditFilter
}

// Profile is a database profile.
type Profile struct {
	Name, Type, DSN  string
	Default, Running bool
}

// ProfileStore reads and saves the profiles; the frontend validates nothing.
type ProfileStore struct {
	Types []string
	List  func() ([]Profile, error)
	// Put adds p, or replaces the profile old ("" adds), renaming it if the
	// names differ.
	Put    func(old string, p Profile) error
	Delete func(name string) error
	// SetDefault makes name the default profile; "" removes the default.
	SetDefault func(name string) error
}

// Options is what the GUI gets from the composition root.
type Options struct {
	Client client.Client
	// Test adds the developer test entries.
	Test bool
	// Version and Database (the type) go into issue reports.
	Version, Database string
	// Profile is the database profile, "" without one.
	Profile string
	Prefs   Prefs
	// SavePrefs persists changed settings; nil keeps them for the session.
	SavePrefs func(Prefs) error
	// Migrate copies the database into another; nil hides migration.
	Migrate func(ctx context.Context, dbType, dsn string, opts client.ExportOptions) error
	// Profiles manages the database profiles in the settings; nil hides them.
	Profiles *ProfileStore
	// ConfigFile and LogFile are shown in the settings.
	ConfigFile, LogFile string
}

// Available reports why a window cannot open, before anything is set up.
func Available() error { return available() }

// Run opens the main window and returns when it closes or ctx is done.
func Run(ctx context.Context, o Options) (err error) {
	if err := available(); err != nil {
		return err
	}
	w := gg.NewWindow(gg.WindowCfg{
		State:  newApp(o),
		Title:  windowTitle(o),
		Width:  1100,
		Height: 720,
		OnInit: func(w *gg.Window) {
			w.SetLocale(kit.Locale())
			kit.ApplyTheme(w, o.Prefs.Theme)
			w.SetView(mainView)
		},
	})
	stop := context.AfterFunc(ctx, func() { w.QueueCommand(func(w *gg.Window) { w.Close() }) })
	defer stop()
	defer func() {
		// a backend that fails past its own error checks panics
		if r := recover(); r != nil {
			err = fmt.Errorf("graphical interface: %v", r)
		}
	}()
	err = start(w)
	// the window's context is done: running operations are cancelled
	kit.Wait()
	return err
}

// windowTitle names the app and, with one, the profile.
func windowTitle(o Options) string {
	if o.Profile == "" {
		return "Keymaster"
	}
	return "Keymaster · " + o.Profile
}

// tr translates a message ID.
func tr(id string) string { return i18n.T(id) }
