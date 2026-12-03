// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// main.go sets up the command-line interface (CLI) for the Keymaster
// application using the Cobra library. It defines the root command,
// subcommands (like deploy, audit, rotate-key), flags, and the main
// entry point for execution.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"runtime/debug"

	stdlog "log"

	_ "github.com/go-sql-driver/mysql" // Blank import for migrate command
	_ "github.com/jackc/pgx/v5/stdlib" // Blank import for migrate command
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	log "github.com/charmbracelet/log"
	bun "github.com/toeirei/keymaster/client/bunrewrite"
	"github.com/toeirei/keymaster/config"
	"github.com/toeirei/keymaster/core"
	"github.com/toeirei/keymaster/core/deploy"
	"github.com/toeirei/keymaster/ui/i18n"
	"github.com/toeirei/keymaster/ui/tui"
)

var version = "dev"   // this will be set by the linker
var gitCommit = "dev" // set at build time with the short commit SHA
var buildDate = ""    // set at build time (RFC3339)
var cfgFile string

var verbose bool
var showVersionFlag bool
var auditReferrer string

// TODO should be moved to project root
var appConfig config.Config

func setupDefaultServices(cmd *cobra.Command, args []string) error {
	return setupServices(cmd, args, true)
}

// setupServices loads config and initializes i18n, and - only when
// initLegacyStore is set - bootstraps the legacy core/db store. The TUI runs
// entirely on the bunrewrite client, which opens and migrates the database
// itself; letting core/db migrate the same DSN replays the legacy SQL
// migrations over a schema bun already owns.
func setupServices(cmd *cobra.Command, args []string, initLegacyStore bool) error {
	// Load optional config file argument from cli
	optionalConfigPath, err := getConfigPathFromCli(cmd)
	if err != nil {
		return err
	}

	// Diagnostic: print current working directory and KEYMASTER-related env vars
	if verbose {
		if wd, wderr := os.Getwd(); wderr == nil {
			log.Infof("startup cwd: %s", wd)
		}
		// Print any environment variables that might affect config discovery/parsing
		for _, e := range os.Environ() {
			if strings.HasPrefix(e, "KEYMASTER_") || strings.HasPrefix(e, "KEYMASTER") || strings.HasPrefix(e, "CONFIG") {
				log.Infof("env: %s", e)
			}
		}
	}

	// Load config
	defauls := map[string]any{
		"database.type": "sqlite",
		"database.dsn":  "./keymaster.db",
		"language":      "en",
	}

	appConfig, err = config.LoadConfig[config.Config](cmd, defauls, optionalConfigPath)
	// A "file not found" error is expected on first run, so we handle it specifically.
	// Other errors during loading are usually fatal, but allow debugging when the
	// error is due to control characters in YAML (so `keymaster debug` can run).
	if errors.As(err, &viper.ConfigFileNotFoundError{}) {
		// This is the first run, or the config file was deleted. Create a default one.
		if writeErr := config.WriteConfigFile(&appConfig, false); writeErr != nil {
			// Log a warning but don't fail, as the app can run on defaults.
			log.Warnf("Warning: could not write default config file: %v", writeErr)
		}
	} else if err != nil {
		// If it's a YAML parse error caused by control characters, log a
		// user-friendly message pointing users at the `debug` command, but
		// continue running on defaults so the app is still usable.
		if strings.Contains(err.Error(), "control characters are not allowed") {
			used := viper.ConfigFileUsed()
			if used == "" {
				log.Errorf("The config appears to be invalid (parse error). Run 'keymaster debug' to inspect configuration files: %v", err)
			} else {
				log.Errorf("The config you are using (%s) appears to be invalid: %v. Run 'keymaster debug' to inspect and fix it.", used, err)
			}
		} else {
			return fmt.Errorf("error loading config: %w", err)
		}
	}

	// If no config file was used (viper didn't load one), always write a default
	// config for the user so subsequent runs have a persisted file to inspect.
	if viper.ConfigFileUsed() == "" {
		if writeErr := config.WriteConfigFile(&appConfig, false); writeErr != nil {
			log.Warnf("Warning: could not write default config file: %v", writeErr)
		} else if verbose {
			log.Info("Wrote default config to user config path")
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

	// Initialize i18n
	i18n.Init(appConfig.Language)

	if !initLegacyStore {
		return nil
	}

	// Initialize the database if not already initialized by tests or earlier setup.
	if !core.IsDBInitialized() {
		if err := core.InitDB(appConfig.Database.Type, appConfig.Database.Dsn); err != nil {
			return i18n.WrapError(err, "config.error_init_db")
		}
	}

	// Recover from any previous crashes
	if err := core.RecoverFromCrash(); err != nil {
		log.Errorf("Bootstrap recovery error: %v", err)
	}

	// Start background session reaper
	core.StartSessionReaper()

	core.SetAuditContext("cli", sanitizeAuditReferrer(auditReferrer))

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
	// Explicitly register package defaults into `core` to avoid relying on
	// import-order side-effects. This preserves previous behavior while
	// making wiring explicit for tests and alternative bootstraps.
	deploy.InitializeDefaults()
	// Install signal handler for graceful shutdown of bootstrap sessions
	core.InstallSignalHandler()

	// Set up cleanup store for bootstrap operations
	defer func() {
		if err := core.CleanupAllActiveSessions(); err != nil {
			log.Errorf("Error during final cleanup: %v", err)
		} else if verbose {
			log.Info("Bootstrap cleanup complete.")
		}
	}()

	rootCmd := NewRootCmd()

	if err := rootCmd.Execute(); err != nil {
		return err
	}

	return nil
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
		Run: func(cmd *cobra.Command, args []string) {
			// i18n is initialized by PersistentPreRunE; the client opens and
			// migrates the database itself.
			logger := stdlog.New(os.Stdout, "[tui] ", stdlog.LstdFlags)
			client, err := bun.NewBunClient(appConfig, logger, "keymaster cli")
			if err != nil {
				fmt.Fprintf(os.Stderr, "failed to initialize TUI client: %v\n", err)
				os.Exit(1)
			}
			defer func() {
				_ = client.Close(cmd.Context())
			}()
			test, _ := cmd.Flags().GetBool("test")
			_ = tui.RunWithClient(client, test)
		},
	}

	// Assigned after the literal so the closure can recognize the root command
	// itself - the bare `keymaster` invocation that launches the TUI - and skip
	// the legacy core/db store for it.
	cmd.PersistentPreRunE = func(c *cobra.Command, args []string) error {
		if showVersionFlag {
			v, commit, date := resolveBuildVersion(nil)
			compositeVersion := v
			if commit != "" && commit != "dev" {
				compositeVersion = compositeVersion + " (" + commit + ")"
			}
			if date != "" {
				compositeVersion = compositeVersion + " built: " + date
			}
			fmt.Println(compositeVersion)
			os.Exit(0)
		}
		if verbose {
			core.SetDBDebug(true)
		}
		return setupServices(c, args, c != cmd && !isClientOnly(c))
	}

	v, c, d := resolveBuildVersion(nil)
	compositeVersion := v
	if c != "" && c != "dev" {
		compositeVersion = compositeVersion + " (" + c + ")"
	}
	if d != "" {
		compositeVersion = compositeVersion + " built: " + d
	}
	cmd.Version = compositeVersion

	// Register debug command
	cmd.AddCommand(debugCmd)

	// Register the key tooling commands
	cmd.AddCommand(showKeysCmd, importCmd, exportSSHConfigCmd)

	// Register account management command
	registerAccountCommands()
	cmd.AddCommand(accountCmd)

	// Register key management command
	registerKeyCommands()
	cmd.AddCommand(keyCmd)

	// Define flags
	cmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Enable verbose output (sets -v for DB logs)")
	cmd.PersistentFlags().BoolVarP(&showVersionFlag, "version", "V", false, "Print version and exit")
	cmd.PersistentFlags().StringVar(&auditReferrer, "referrer", "", "Optional referrer metadata included in audit logs")
	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file")
	cmd.PersistentFlags().String("language", "en", `TUI language ("en", "de")`)
	applyDefaultFlags(cmd)
	cmd.Flags().Bool("test", false, "Show the developer test menu in the TUI")
	// Add subcommand flags
	applyDefaultFlags(deployCmd)
	applyDefaultFlags(auditCmd)
	for _, c := range []*cobra.Command{rotateKeyCmd, dbMaintainCmd, backupCmd, restoreCmd} {
		applyDefaultFlags(c)
	}
	applyDefaultFlags(migrateCmd)
	applyDefaultFlags(decommissionCmd)
	registerOperationCommands()
	registerMaintenanceCommands()
	applyDefaultFlags(showKeysCmd)
	applyDefaultFlags(importCmd)
	applyDefaultFlags(exportSSHConfigCmd)

	// Add a lightweight `version` subcommand so users and CI can run `keymaster version`.
	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			// Re-resolve build info so the subcommand shows the same values
			resolvedVersion := version
			resolvedCommit := gitCommit
			resolvedDate := buildDate
			if info, ok := debug.ReadBuildInfo(); ok {
				if info.Main.Version != "" && info.Main.Version != "(devel)" {
					resolvedVersion = info.Main.Version
				}
				for _, s := range info.Settings {
					switch s.Key {
					case "vcs.revision":
						if s.Value != "" {
							resolvedCommit = s.Value
						}
					case "vcs.time":
						if s.Value != "" {
							resolvedDate = s.Value
						}
					}
				}
			}

			fmt.Printf("version: %s\n", resolvedVersion)
			fmt.Printf("commit: %s\n", resolvedCommit)
			if resolvedDate != "" {
				fmt.Printf("built: %s\n", resolvedDate)
			}
		},
	}

	// Add subcommands to the newly created root command.
	cmd.AddCommand(
		deployCmd,
		rotateKeyCmd,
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

// resolveBuildVersion computes the best-available version, commit and build
// date for the running binary. If `info` is nil, it reads build info from
// the runtime. This helper is separated to make unit testing straightforward.
func resolveBuildVersion(info *debug.BuildInfo) (versionOut, commitOut, dateOut string) {
	resolvedVersion := version
	resolvedCommit := gitCommit
	resolvedDate := buildDate

	var ok bool
	if info == nil {
		if infoLocal, found := debug.ReadBuildInfo(); found {
			info = infoLocal
			ok = true
		}
	} else {
		ok = true
	}

	if ok && info != nil {
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			resolvedVersion = info.Main.Version
		}
		// If Main doesn't contain the version (some build paths), try to
		// find our module in the dependencies and use that version.
		if (resolvedVersion == "dev" || resolvedVersion == "(devel)") && info.Deps != nil {
			for _, dep := range info.Deps {
				if dep.Path == "github.com/toeirei/keymaster" && dep.Version != "" {
					resolvedVersion = dep.Version
					break
				}
			}
		}

		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				if s.Value != "" {
					resolvedCommit = s.Value
				}
			case "vcs.time":
				if s.Value != "" {
					resolvedDate = s.Value
				}
			}
		}
	}

	// As a last resort, if no version was discovered, but a gitCommit was
	// provided via ldflags, show that to aid support.
	if resolvedVersion == "dev" && gitCommit != "dev" && gitCommit != "" {
		resolvedVersion = gitCommit
	}

	return resolvedVersion, resolvedCommit, resolvedDate
}

// promptForConfirmation displays a prompt and reads a line from stdin.
func promptForConfirmation(prompt string) string {
	fmt.Print(prompt)
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	return strings.TrimSpace(strings.ToLower(answer))
}
