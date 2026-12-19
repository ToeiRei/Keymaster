// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// main.go sets up the command-line interface (CLI) for the Keymaster
// application using the Cobra library. It defines the root command,
// subcommands (like deploy, audit, rotate-key), flags, and the main
// entry point for execution.
package cli

import (
	"context"
	"errors"
	"fmt"
	stdlog "log"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/toeirei/keymaster/v2/buildvars"
	kmclient "github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	"github.com/toeirei/keymaster/v2/internal/logging"
	"github.com/toeirei/keymaster/v2/ui/tui"
)

var cfgFile string

var verbose int
var showVersionFlag bool
var auditReferrer string

// TODO should be moved to project root
var appConfig config.Config

// setupServices loads configuration and initializes i18n.
func setupServices(cmd *cobra.Command) error {
	configProblem = nil
	// Load optional config file argument from cli
	optionalConfigPath, err := getConfigPathFromCli(cmd)
	if err != nil {
		return err
	}

	slog.Info("startup")

	// Load config
	defauls := map[string]any{
		"database.type":          "sqlite",
		"database.dsn":           "./keymaster.db",
		"logging.level":          defaultLogLevel,
		"logging.retention_days": defaultLogRetentionDays,
		"language":               "en",
		"dashboard_audit_filter": "notable",
	}

	appConfig, err = config.LoadConfig[config.Config](cmd.Flags(), defauls, optionalConfigPath)
	// A "file not found" error is expected on first run, so we handle it specifically.
	// Other errors during loading are usually fatal, but allow debugging when the
	// error is due to control characters in YAML (so `keymaster debug` can run).
	if errors.As(err, &viper.ConfigFileNotFoundError{}) {
		// This is the first run, or the config file was deleted. Create a default one.
		if writeErr := config.Save(); writeErr != nil {
			// Log a warning but don't fail, as the app can run on defaults.
			slog.Warn("could not write default config file", "error_category", errcat.Of(writeErr))
		}
	} else if err != nil {
		// If it's a YAML parse error caused by control characters, log a
		// user-friendly message pointing users at the `debug` command, but
		// continue running on defaults so the app is still usable.
		if strings.Contains(err.Error(), "control characters are not allowed") {
			configProblem = err
			// LoadConfig stopped at the broken file: run on the defaults
			appConfig = config.Config{}
			if err := viper.Unmarshal(&appConfig); err != nil {
				return fmt.Errorf("error loading config defaults: %w", err)
			}
			slog.Error("The config appears to be invalid. Run 'keymaster debug' to inspect and fix it",
				"path", viper.ConfigFileUsed(), "error", err.Error(), "error_category", errcat.Of(err))
		} else {
			return fmt.Errorf("error loading config %s: %w", viper.ConfigFileUsed(), err)
		}
	}

	// If no config file was used (viper didn't load one), always write a default
	// config for the user so subsequent runs have a persisted file to inspect.
	if viper.ConfigFileUsed() == "" {
		if writeErr := config.Save(); writeErr != nil {
			slog.Warn("could not write default config file", "error_category", errcat.Of(writeErr))
		} else {
			slog.Info("wrote default config to user config path")
		}
	}

	// Post-process config to ensure critical values are not empty, falling back to defaults.
	// This handles cases where the user's config file has empty values for these fields.
	// We also update viper's internal state to ensure subsequent saves are correct.
	if appConfig.Database.Type == "" {
		appConfig.Database.Type = defauls["database.type"].(string)
		viper.Set("database.type", appConfig.Database.Type)
	}
	if appConfig.Database.Dsn == "" {
		appConfig.Database.Dsn = defauls["database.dsn"].(string)
		viper.Set("database.dsn", appConfig.Database.Dsn)
	}
	if appConfig.Language == "" {
		appConfig.Language = defauls["language"].(string)
		viper.Set("language", appConfig.Language)
	}
	if !kmclient.AuditFilter(appConfig.DashboardAuditFilter).Valid() {
		return fmt.Errorf("invalid dashboard_audit_filter %q", appConfig.DashboardAuditFilter)
	}

	// logging.path has no default, so a saved config leaves it out; the
	// environment can still set it, which the config struct does not see
	if viper.IsSet("logging.path") {
		path := viper.GetString("logging.path")
		appConfig.Logging.Path = &path
	}

	// Initialize i18n
	i18n.Init(appConfig.Language)

	return nil
}

func sanitizeAuditReferrer(referrer string) string {
	referrer = strings.TrimSpace(referrer)
	if len(referrer) > 255 {
		referrer = referrer[:255]
	}
	return referrer
}

// Execute runs the CLI entrypoint. The cmd/keymaster main package should
// call this function and handle process exit.
func Execute() error {
	// slog.SetDefault also redirects the standard log package into the new
	// handler, and restoring the previous slog logger does not undo that;
	// restore the standard logger's own output and flags as well.
	previous, previousOutput, previousFlags := slog.Default(), stdlog.Writer(), stdlog.Flags()
	defer func() {
		slog.SetDefault(previous)
		stdlog.SetOutput(previousOutput)
		stdlog.SetFlags(previousFlags)
	}()
	session := &loggingSession{}
	closed := false
	defer func() {
		if !closed {
			// the command panicked
			_ = session.close()
		}
	}()
	// a signal cancels the command, so it returns and closes its client; a
	// second one kills at once
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	context.AfterFunc(ctx, stop)
	ctx = context.WithValue(ctx, loggingContextKey{}, session)
	err := NewRootCmd().ExecuteContext(ctx)
	// without a log file (or before logging started, on a flag mistake) slog
	// would print to the terminal, which shows the error already
	if err != nil && session.file != nil {
		slog.ErrorContext(logging.FileOnly(ctx), "command failed",
			"error", errorText(err, appConfig.Database.Dsn), "error_category", errcat.Of(err))
	}
	closed = true
	return errors.Join(err, session.close())
}

func applyDefaultFlags(cmd *cobra.Command) {
	// Avoid redefining flags if they already exist (NewRootCmd may be called
	// multiple times in tests which creates a new root but uses package-level
	// subcommands). pflag will panic on duplicate flag definitions, so check
	// first.
	if cmd.Flags().Lookup("database.type") == nil {
		cmd.Flags().String("database.type", "sqlite", "Database type (e.g., sqlite, postgres)")
	}
	if cmd.Flags().Lookup("database.dsn") == nil {
		cmd.Flags().String("database.dsn", "./keymaster.db", "Database connection string (DSN)")
	}
}

func getConfigPathFromCli(cmd *cobra.Command) (*string, error) {
	// Load optional config file argument from cli
	// Only proceed if the user has explicitly set the --config flag.
	if cmd.Flags().Changed("config") {
		path, err := cmd.Flags().GetString("config")
		if err != nil {
			// This is unlikely if Changed() is true, but good practice.
			return nil, fmt.Errorf("could not read --config flag: %w", err)
		}

		// If the flag is set but the value is empty, do nothing.
		if path == "" {
			return nil, nil
		}

		// Make sure the user-provided file exists to avoid unwanted behavior.
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("config file specified via --config flag not found or is not accessible: %w", err)
		}
		return &path, nil // Return the valid path
	}
	return nil, nil
}

// NewRootCmd creates and configures a new root cobra command.
// This function is used to create the main application command as well as
// fresh instances for isolated testing.
func NewRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "keymaster",
		Short: "Keymaster is a lightweight, agentless SSH access manager.",
		Long: `Keymaster centralizes control of authorized_keys files.
Instead of scattering user keys everywhere, Keymaster plants a single
system key per account and uses it as a foothold to rewrite and
version-control access. A database becomes the source of truth.

Running without a subcommand will launch the interactive TUI.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if profileAmbiguous {
				// the profile picker was left without a choice
				return nil
			}
			// i18n is initialized by PersistentPreRunE; the client opens and
			// migrates the database itself.
			client, err := newClient(appConfig)
			if err != nil {
				return fmt.Errorf("initialize TUI client: %w", err)
			}
			closed := false
			defer func() {
				if !closed {
					// the TUI panicked
					_ = closeClient(cmd, client)
				}
			}()
			test, _ := cmd.Flags().GetBool("test")
			savePrefs := func(p tui.Prefs) error {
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
			prefs := tui.Prefs{appConfig.Language, appConfig.Theme, kmclient.AuditFilter(appConfig.DashboardAuditFilter)}
			configFile, _ := config.SavePath()
			migrate := func(ctx context.Context, dbType, dsn string, opts kmclient.ExportOptions) error {
				return migrateTo(ctx, client, dbType, dsn, opts)
			}
			err = runTUI(cmd.Context(), sessionFromContext(cmd.Context()), func() error {
				return tui.Run(cmd.Context(), tui.Options{client, test, cmd.Version, appConfig.Database.Type, activeProfile, prefs, savePrefs, migrate,
					profileStore(), configFile, profileLogPath(logPath(appConfig.Logging), activeProfile)})
			})
			closed = true
			if closeErr := closeClient(cmd, client); closeErr != nil {
				err = errors.Join(err, fmt.Errorf("close TUI client: %w", closeErr))
			}
			return err
		},
	}

	cmd.PersistentPreRunE = func(c *cobra.Command, args []string) error {
		// Cobra checks required flags and flag groups only after this hook;
		// check them here, so that from here on an error is not a usage
		// mistake and cobra prints only the error, not the usage text.
		if err := c.ValidateRequiredFlags(); err != nil {
			return err
		}
		if err := c.ValidateFlagGroups(); err != nil {
			return err
		}
		c.Root().SilenceUsage = true
		if showVersionFlag {
			fmt.Println(versionLine())
			os.Exit(0)
		}
		session := sessionFromContext(c.Context())
		if session != nil {
			session.start(verbose)
		}
		if err := setupServices(c); err != nil {
			return err
		}
		// commands without a database run whatever the profiles say
		profileProblem = selectProfile(c)
		if profileProblem != nil && needsDatabase(c) {
			return profileProblem
		}
		if profileAmbiguous && c == c.Root() {
			// the TUI asks, before logging starts, so the log goes to the
			// chosen profile's file
			if err := pickProfile(c); err != nil {
				return err
			}
			if profileAmbiguous {
				return nil
			}
		}
		if profileAmbiguous && needsDatabase(c) {
			return errProfileAmbiguous()
		}
		if session != nil {
			path := profileLogPath(logPath(appConfig.Logging), activeProfile)
			if err := session.configure(verbose, path, appConfig.Logging.Level, appConfig.Logging.RetentionDays); err != nil {
				return fmt.Errorf("configure logging: %w", err)
			}
			slog.Info("command started", "command", c.CommandPath(), "profile", activeProfile, "db_type", appConfig.Database.Type)
			slog.Debug("logging initialized")
		}
		return nil
	}

	cmd.Version = versionLine()

	// Register debug command
	cmd.AddCommand(debugCmd)

	// Register the profile commands
	registerProfileCommands()
	cmd.AddCommand(profileCmd)

	// Register the key tooling commands
	cmd.AddCommand(showKeysCmd, importCmd, exportSSHConfigCmd)

	// Register account management command
	registerAccountCommands()
	cmd.AddCommand(accountCmd)

	// Register key management command
	registerKeyCommands()
	cmd.AddCommand(keyCmd)

	// Register tag and rule commands (and the tag subcommands of key and account)
	registerTagCommands()
	cmd.AddCommand(tagCmd, ruleCmd)

	// Define flags
	cmd.PersistentFlags().CountVarP(&verbose, "verbose", "v", "Increase console log verbosity (repeat up to three times)")
	cmd.PersistentFlags().BoolVarP(&showVersionFlag, "version", "V", false, "Print version and exit")
	cmd.PersistentFlags().StringVar(&auditReferrer, "referrer", "", "Optional referrer metadata included in audit logs")
	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file")
	cmd.PersistentFlags().String("profile", "", "Database profile from the config (default: default_profile, or the only one)")
	cmd.PersistentFlags().String("language", "en", `TUI language ("en", "de")`)
	applyDefaultFlags(cmd)
	cmd.Flags().Bool("test", false, "Show the developer test menu in the TUI")
	_ = cmd.Flags().MarkHidden("test")
	// Add subcommand flags
	applyDefaultFlags(deployCmd)
	applyDefaultFlags(auditCmd)
	for _, c := range []*cobra.Command{rotateKeyCmd, probeCmd, dbMaintainCmd, backupCmd, restoreCmd} {
		applyDefaultFlags(c)
	}
	applyDefaultFlags(migrateCmd)
	applyDefaultFlags(decommissionCmd)
	registerOperationCommands()
	registerMaintenanceCommands()
	registerTransferCommands()
	applyDefaultFlags(showKeysCmd)
	applyDefaultFlags(importCmd)
	applyDefaultFlags(exportSSHConfigCmd)
	applyDefaultFlags(debugCmd)
	for _, parent := range []*cobra.Command{accountCmd, keyCmd, tagCmd, ruleCmd} {
		for _, c := range parent.Commands() {
			applyDefaultFlags(c)
		}
	}

	// Add a lightweight `version` subcommand so users and CI can run `keymaster version`.
	versionCmd := &cobra.Command{
		Use:         "version",
		Short:       "Print version",
		Annotations: map[string]string{annotationNoDatabase: "true"},
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("version: %s\n", buildvars.Full)
			if buildvars.Commit != "" {
				fmt.Printf("commit: %s\n", buildvars.Commit)
			}
			if buildvars.Date != "" {
				fmt.Printf("built: %s\n", buildvars.Date)
			}
		},
	}

	// Add subcommands to the newly created root command.
	cmd.AddCommand(
		deployCmd,
		rotateKeyCmd,
		probeCmd,
		auditCmd,
		transferCmd,
		dbMaintainCmd,
		backupCmd,
		restoreCmd,
		migrateCmd,
		decommissionCmd,
		versionCmd,
	)

	return cmd
}

// runTUI runs a TUI with terminal logging off. A TUI that ends because ctx
// was cancelled (Ctrl+C or a termination signal) is a regular exit.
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

// versionLine is the version on one line, with the commit and date when known.
func versionLine() string {
	line := buildvars.Full
	if buildvars.Commit != "" {
		line += " (" + buildvars.Commit + ")"
	}
	if buildvars.Date != "" {
		line += " built: " + buildvars.Date
	}
	return line
}
