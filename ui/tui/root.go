// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package tui is the keymaster TUI, built on the kit runtime.
package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/tui/database"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/profiles"
	"github.com/toeirei/keymaster/v2/ui/tui/settings"
)

// Prefs are the persistent user settings.
type Prefs = settings.Prefs

type Options struct {
	Client client.Client
	// Test adds the developer "Test" menu.
	Test bool
	// Version and Database (the type) go into issue reports.
	Version, Database string
	// Profile is the database profile, "" without one.
	Profile string
	Prefs   Prefs
	// SavePrefs persists changed settings; nil keeps them for the session.
	SavePrefs func(Prefs) error
	// Migrate copies the database of a client into another; nil hides migration.
	Migrate database.Migrate
	// Profiles manages the database profiles in the settings; nil hides them.
	Profiles *ProfileStore
	// ConfigFile and LogFile are shown in the settings; "" hides the config
	// file and means no log file.
	ConfigFile, LogFile string
}

// ProfileStore reads and saves the database profiles.
type ProfileStore = profiles.Store

// Profile is a database profile.
type Profile = profiles.Profile

type Root struct {
	opts      Options
	stack     *layout.Stack
	help      *widget.KeyHelp
	header    header
	passwords *passwords
}

// [Root] implements [kit.Component]
var _ kit.Component = (*Root)(nil)

// [Root] implements [kit.Container]
var _ kit.Container = (*Root)(nil)

func New(o Options) *Root {
	r := &Root{opts: o, help: widget.NewKeyHelp(), header: header{logoTitle, profileLabel(shownProfile(o), o.Database), "dashboard.subtitle"}, passwords: newPasswords(o.Client)}
	r.stack = layout.NewStack(layout.Vertical,
		layout.Item{Comp: &r.header, Size: layout.Func(headerHeight)},
		layout.Item{Comp: newContent(o), Size: layout.Flex(1)},
		layout.Item{Comp: &footer{r.help}, Size: layout.Fit()},
	)
	r.stack.Focus = 1
	return r
}

// [Root] implements [kit.Mounter]
var _ kit.Mounter = (*Root)(nil)

// [Root] implements [kit.Handler]
var _ kit.Handler = (*Root)(nil)

// Mount waits for calls that need the server's password.
func (r *Root) Mount(c *kit.Ctx) tea.Cmd { return r.passwords.listen(c) }

func (r *Root) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	if a, ok := msg.(passwordAsk); ok {
		a.open(c)
		return r.passwords.listen(c)
	}
	return nil
}

func (r *Root) Children() []kit.Component   { return []kit.Component{r.stack} }
func (r *Root) FocusedChild() kit.Component { return r.stack }

func (r *Root) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(r.stack, 0, 0, w, h) }

// Options are the app-wide settings: title, theme, ctrl+c and the help toggle.
func (r *Root) Options() []kit.Option {
	return appOptions(r.help, r.opts.Prefs.Theme, r.header.label)
}

// appOptions are the settings every Keymaster app shares; label names the
// database in the window title.
func appOptions(help *widget.KeyHelp, themeName, label string) []kit.Option {
	title := "Keymaster " + buildvars.Version
	if label != "" {
		title += " [" + label + "]"
	}
	opts := []kit.Option{
		kit.WithTitle(title, " | "),
		kit.WithCapture(func(*kit.Ctx) []kit.Binding {
			return []kit.Binding{{Key: keys.ForceQuit(), Do: func(*kit.Ctx) tea.Cmd { return tea.Quit }, Hidden: true}}
		}),
		kit.WithFallback(func(*kit.Ctx) []kit.Binding {
			return []kit.Binding{help.Binding()}
		}),
	}
	if t, ok := theme.Find(theme.Builtin(), themeName); ok {
		opts = append(opts, kit.WithTheme(t))
	}
	return opts
}

func Run(ctx context.Context, o Options) error {
	r := New(o)
	return kit.Run(ctx, r, r.Options()...)
}
