// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/inconshreveable/mousetrap"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	kmclient "github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/internal/errcat"
)

// uiPrefs are the settings an interactive frontend shows and saves.
type uiPrefs struct {
	Language string
	Theme    string
	Activity kmclient.AuditFilter
	// GUITheme is the GUI's own theme, apart from the TUI's.
	GUITheme string
	// the rest is the GUI's too, as in [config.Config]
	GUIBackground, GUIName, GUIAvatar, GUIHiddenHints, GUIUnlocked, GUISound, GUISidebar string
}

// frontendRun is what an interactive frontend gets from the composition root.
type frontendRun struct {
	Client  kmclient.Client
	Test    bool
	Version string
	// Database is the database type.
	Database string
	// Profile is the active profile, "" without one.
	Profile   string
	Prefs     uiPrefs
	SavePrefs func(uiPrefs) error
	// Window is how large the window of a graphical frontend was the last
	// time; SaveWindow remembers it.
	Window     string
	SaveWindow func(string)
	// Open opens the database of another profile in place of Client.
	Open     func(profile string) (opened, error)
	Migrate  func(ctx context.Context, source kmclient.Client, dbType, dsn string, opts kmclient.ExportOptions) error
	Profiles profileOps
	// ConfigFile and LogFile are shown in the settings.
	ConfigFile, LogFile string
	// Restart starts the program again, with profile, once the frontend
	// has ended.
	Restart func(profile string)
}

// frontend is an interactive frontend.
type frontend struct {
	// run runs the frontend until it quits.
	run func(ctx context.Context, f frontendRun) error
	// check reports why it cannot start, before the database is opened;
	// nil if it always can.
	check func() error
	// graphical frontends do not draw in the terminal.
	graphical bool
	// pick asks for the start profile; "" if the user quit without one.
	pick func(ctx context.Context, choices []profileChoice, prefs uiPrefs) (string, error)
}

var (
	tuiFrontend = &frontend{runTUIFrontend, nil, false, pickProfileTUI}
	guiFrontend = &frontend{runGUIFrontend, guiAvailable, true, pickProfileGUI}
)

// rootFrontend is the frontend the root command starts, or nil if the build
// has none; then the root command prints help. --graphical and a start from
// the Windows Explorer pick the GUI.
func rootFrontend(cmd *cobra.Command) *frontend {
	if g, _ := cmd.Flags().GetBool("graphical"); g || startedFromExplorer(cmd) {
		return guiFrontend
	}
	if tuiBuilt {
		return tuiFrontend
	}
	if guiBuilt {
		return guiFrontend
	}
	return nil
}

// detachFromExplorer closes the console Windows opened for a double-click
// before a graphical frontend shows a window.
func detachFromExplorer(cmd *cobra.Command, fe *frontend) {
	if !fe.graphical || !startedFromExplorer(cmd) {
		return
	}
	if session := sessionFromContext(cmd.Context()); session != nil && session.console != nil {
		session.console.SetEnabled(false)
	}
	releaseConsole()
}

// startedFromExplorer reports a double-click on the executable in the Windows
// Explorer: no arguments, and a console of our own.
func startedFromExplorer(cmd *cobra.Command) bool {
	return guiBuilt && cmd == cmd.Root() && len(os.Args) == 1 && mousetrap.StartedByExplorer()
}

// frontendNames lists the frontends compiled into this build.
func frontendNames() []string {
	var names []string
	for _, f := range []struct {
		name  string
		built bool
	}{{"cli", cliBuilt}, {"tui", tuiBuilt}, {"gui", guiBuilt}} {
		if f.built {
			names = append(names, f.name)
		}
	}
	return names
}

// rootLong is the root command's help text for the frontends in this build.
func rootLong() string {
	long := `Keymaster centralizes control of authorized_keys files.
Instead of scattering user keys everywhere, Keymaster plants a single
system key per account and uses it as a foothold to rewrite and
version-control access. A database becomes the source of truth.

This build contains: ` + strings.Join(frontendNames(), ", ") + "."
	if !serverBuilt {
		long += "\nIt works with a server, not with a database of its own; see 'keymaster profile add'."
	}
	switch {
	case tuiBuilt && guiBuilt:
		long += "\nRunning without a subcommand will launch the interactive TUI; --graphical opens the GUI."
	case tuiBuilt:
		long += "\nRunning without a subcommand will launch the interactive TUI."
	case guiBuilt:
		long += "\nRunning without a subcommand will open the graphical interface."
	}
	return long
}

// runTUI runs a terminal frontend with terminal logging off. A frontend that
// ends because ctx was cancelled (Ctrl+C or a termination signal) is a
// regular exit.
func runTUI(ctx context.Context, session *loggingSession, run func() error) error {
	if session != nil && session.console != nil {
		session.console.SetEnabled(false)
		defer session.console.SetEnabled(true)
	}
	if err := run(); err != nil && ctx.Err() == nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}

// currentPrefs are the frontend settings from the configuration.
func currentPrefs() uiPrefs {
	return uiPrefs{appConfig.Language, appConfig.Theme, kmclient.AuditFilter(appConfig.DashboardAuditFilter), appConfig.GUITheme,
		appConfig.GUIBackground, appConfig.GUIName, appConfig.GUIAvatar, appConfig.GUIHiddenHints, appConfig.GUIUnlocked, appConfig.GUISound, appConfig.GUISidebar}
}

// savePrefs persists the frontend settings; on failure the configuration
// keeps its previous values.
func savePrefs(p uiPrefs) error {
	configMu.Lock()
	defer configMu.Unlock()
	keys := []string{"language", "theme", "dashboard_audit_filter", "gui_theme", "gui_background", "gui_name", "gui_avatar", "gui_hidden_hints", "gui_unlocked", "gui_sound", "gui_sidebar"}
	prev := make([]string, len(keys))
	for i, k := range keys {
		prev[i] = viper.GetString(k)
	}
	for i, v := range []string{p.Language, p.Theme, string(p.Activity), p.GUITheme, p.GUIBackground, p.GUIName, p.GUIAvatar, p.GUIHiddenHints, p.GUIUnlocked, p.GUISound, p.GUISidebar} {
		viper.Set(keys[i], v)
	}
	if err := config.Save(); err != nil {
		for i, k := range keys {
			viper.Set(k, prev[i])
		}
		return err
	}
	return nil
}

// saveWindow remembers how large the window was. That is not worth an error:
// if it fails, the next window opens as this one did.
func saveWindow(size string) {
	configMu.Lock()
	defer configMu.Unlock()
	if err := config.Remember("gui_window", size); err != nil {
		slog.Debug("cannot save the size of the window", "error_category", errcat.Of(err))
	}
}
