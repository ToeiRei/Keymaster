// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	kmclient "github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
)

// uiPrefs are the settings an interactive frontend shows and saves.
type uiPrefs struct {
	Language string
	Theme    string
	Activity kmclient.AuditFilter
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
	Migrate   func(ctx context.Context, dbType, dsn string, opts kmclient.ExportOptions) error
	Profiles  profileOps
	// ConfigFile and LogFile are shown in the settings.
	ConfigFile, LogFile string
}

// frontend runs an interactive frontend until it quits.
type frontend func(ctx context.Context, run frontendRun) error

// rootFrontend is the frontend the root command starts, or nil if the build
// has none; then the root command prints help.
func rootFrontend(*cobra.Command) frontend {
	if tuiBuilt {
		return runTUIFrontend
	}
	return nil
}

// frontendNames lists the frontends compiled into this build.
func frontendNames() []string {
	var names []string
	for _, f := range []struct {
		name  string
		built bool
	}{{"cli", cliBuilt}, {"tui", tuiBuilt}} {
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
	if tuiBuilt {
		long += "\nRunning without a subcommand will launch the interactive TUI."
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
	return uiPrefs{appConfig.Language, appConfig.Theme, kmclient.AuditFilter(appConfig.DashboardAuditFilter)}
}

// savePrefs persists the frontend settings; on failure the configuration
// keeps its previous values.
func savePrefs(p uiPrefs) error {
	configMu.Lock()
	defer configMu.Unlock()
	keys := []string{"language", "theme", "dashboard_audit_filter"}
	prev := make([]string, len(keys))
	for i, k := range keys {
		prev[i] = viper.GetString(k)
	}
	for i, v := range []string{p.Language, p.Theme, string(p.Activity)} {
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
