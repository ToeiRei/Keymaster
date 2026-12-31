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
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/person"
	"github.com/toeirei/keymaster/v2/ui/gui/settings"
	"github.com/toeirei/keymaster/v2/ui/gui/sound"
)

// ErrUnsupported is returned where go-gui has no backend, such as Intel Macs.
var ErrUnsupported = errors.New("the graphical interface is not available on this platform")

// ErrNoDisplay is returned when there is no display to open a window on.
var ErrNoDisplay = errors.New("no display found (DISPLAY and WAYLAND_DISPLAY are unset)")

// Prefs are the settings the GUI shows and saves.
type Prefs = settings.Prefs

// Profile is a database profile.
type Profile = settings.Profile

// Person is who uses the GUI, as it is saved.
type Person = person.Person

// Opened is a database the GUI has changed to.
type Opened struct {
	Client client.Client
	// Database is the type, Profile the name, as in [Options].
	Database, Profile string
}

// ProfileStore reads and saves the profiles; the frontend validates nothing.
type ProfileStore = settings.ProfileStore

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
	// Window is how large the window was the last time, "" if that is not
	// known; SaveWindow remembers it, nil does not.
	Window     string
	SaveWindow func(string)
	// Open opens the database of another profile; the client before stays
	// usable for work under way. Nil shows no profiles to change to.
	Open func(profile string) (Opened, error)
	// Migrate copies the database of source into another; nil hides migration.
	Migrate func(ctx context.Context, source client.Client, dbType, dsn string, opts client.ExportOptions) error
	// Profiles manages the database profiles in the settings; nil hides them.
	Profiles *ProfileStore
	// ConfigFile and LogFile are shown in the settings.
	ConfigFile, LogFile string
	// Restart is told that the program shall start again, with profile, once
	// the window is closed; nil offers no restart.
	Restart func(profile string)
}

// Available reports why a window cannot open, before anything is set up.
func Available() error { return available() }

// Run opens the main window and returns when it closes or ctx is done.
func Run(ctx context.Context, o Options) error {
	if err := available(); err != nil {
		return err
	}
	stage.AddFont()
	f := newFraming(o.Window)
	w := gg.NewWindow(gg.WindowCfg{
		State:       newApp(o),
		Title:       windowTitle(o),
		Width:       f.opened.width,
		Height:      f.opened.height,
		Decorations: gg.DecorationHiddenTitlebar,
		IconPNG:     appIcon,
		// finds the desktop entry in contrib
		WMClass: "keymaster",
		OnEvent: func(e *gg.Event, w *gg.Window) {
			if e.Type == gg.EventResized {
				f.resized(w)
			}
			shortcuts(e, w)
		},
		OnInit: func(w *gg.Window) {
			gg.SetLocale(kit.Locale())
			kit.ApplyTheme(w, o.Prefs.Theme)
			a := gg.State[app](w)
			w.SetView(func(w *gg.Window) gg.View {
				v := stage.Opening(w, mainView(w))
				a.uncover(w)
				return v
			})
			nameApp("Keymaster")
			a.sounds = sound.Play
			a.open(w)
			a.uncover(w)
			stage.WatchKeys(w)
			client.OnPassword(o.Client, askPassword(w))
		},
	})
	if f.opened.maximized {
		w.Maximize()
	}
	err := show(ctx, w)
	if now, changed := f.last(w); changed && o.SaveWindow != nil && err == nil {
		o.SaveWindow(now.String())
	}
	return err
}

// askPassword asks for the server's password while a call waits for it.
func askPassword(w *gg.Window) client.AskPassword {
	return func(ctx context.Context, wrong error) (string, error) {
		problem := ""
		if wrong != nil {
			problem = wrong.Error()
		}
		password, err := kit.AskSecret(ctx, w, tr("password.title"), tr("password.prompt"), problem)
		if errors.Is(err, kit.ErrNoAnswer) {
			err = client.ErrPasswordNeeded
		}
		return password, err
	}
}

// open runs a window until it closes or ctx is done.
func open(ctx context.Context, cfg gg.WindowCfg) error {
	if err := available(); err != nil {
		return err
	}
	stage.AddFont()
	return show(ctx, gg.NewWindow(cfg))
}

// show runs w until it closes or ctx is done.
func show(ctx context.Context, w *gg.Window) (err error) {
	stop := context.AfterFunc(ctx, func() { w.QueueCommand(func(w *gg.Window) { w.Close() }) })
	defer stop()
	defer func() {
		// a backend that fails past its own error checks panics
		if r := recover(); r != nil {
			err = fmt.Errorf("graphical interface: %v", r)
		}
	}()
	err = start(w)
	sound.Stop()
	// the window's context is done: running operations are cancelled
	kit.Wait()
	return err
}

// windowTitle names the app and, with one, the profile.
func windowTitle(o Options) string {
	if o.Profile == "" {
		return "Keymaster"
	}
	return "Keymaster · " + o.shown(o.Profile)
}

// shown is the friendly name of the profile called name, else name.
func (o Options) shown(name string) string {
	if o.Profiles != nil {
		// an unreadable list tells why where one manages it
		ps, _ := o.Profiles.List()
		for _, p := range ps {
			if p.Name == name {
				return p.Shown()
			}
		}
	}
	return name
}

// tr translates a message ID.
func tr(id string) string { return i18n.T(id) }
