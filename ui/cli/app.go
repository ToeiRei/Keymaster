// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package cli is Keymaster's command-line interface. NewApp builds a fresh
// command tree without global state.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdlog "log"
	"os"
	"strings"

	log "github.com/charmbracelet/log"
	"github.com/urfave/cli/v3"

	"github.com/toeirei/keymaster/v2/client"
	bun "github.com/toeirei/keymaster/v2/client/bunrewrite"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui"
)

func init() {
	// -v is --verbose, so the version gets -V.
	cli.VersionFlag = &cli.BoolFlag{Name: "version", Aliases: []string{"V"}, Usage: "print the version", HideDefault: true, Local: true}
}

// setting is one configuration value: a persistent flag, its environment
// variable and its key in the config file.
type setting struct {
	flag string
	env  string
	dest *string
	def  string
	help string
}

// key returns the dotted key of the setting in the config file.
func (s setting) key() string { return s.flag }

// app holds the state of one command tree.
type app struct {
	cfg      config.Config
	cfgPath  string
	loader   *config.Loader
	settings []setting
	dirs     []string
	origins  map[string]string // flag name -> where its value came from
	loadErr  error             // config error kept by inspect
	verbose  bool
	referrer string
}

// Execute runs the CLI with the process arguments.
func Execute() error {
	return NewApp(config.SearchDirs(), config.LegacyFile).Run(context.Background(), os.Args)
}

// NewApp builds the command tree. dirs are the discovery directories for
// keymaster.yaml / keymaster.yml; overlays are merged over the found file.
//
// Every setting is declared once: the default is the flag's value, then the
// config file, then the environment, and the command line wins.
func NewApp(dirs []string, overlays ...string) *cli.Command {
	a := &app{dirs: dirs, origins: map[string]string{}}
	a.loader = config.NewLoader(&a.cfgPath, dirs, overlays...)
	def := config.Default()
	a.settings = []setting{
		{"database.type", "KEYMASTER_DATABASE_TYPE", &a.cfg.Database.Type, def.Database.Type, "database type (" + strings.Join(config.DatabaseTypes, ", ") + ")"},
		{"database.dsn", "KEYMASTER_DATABASE_DSN", &a.cfg.Database.Dsn, def.Database.Dsn, "database connection string (DSN)"},
		{"language", "KEYMASTER_LANGUAGE", &a.cfg.Language, def.Language, `TUI language ("en", "de")`},
		{"dashboard_audit_filter", "KEYMASTER_DASHBOARD_AUDIT_FILTER", &a.cfg.DashboardAuditFilter, def.DashboardAuditFilter, `dashboard activity filter ("all", "notable", "attention")`},
	}

	flags := []cli.Flag{
		&cli.StringFlag{
			Name: "config", Usage: "config file (.yaml or .yml); default: discover keymaster.yaml or keymaster.yml",
			Sources: cli.EnvVars("KEYMASTER_CONFIG"), Destination: &a.cfgPath,
		},
		&cli.BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "enable verbose startup output", Destination: &a.verbose},
		&cli.StringFlag{Name: "referrer", Usage: "optional referrer metadata included in audit logs", Destination: &a.referrer},
	}
	for _, s := range a.settings {
		a.loader.Declare(s.key())
		flags = append(flags, &cli.StringFlag{Name: s.flag, Value: s.def, Usage: s.help, Sources: cli.EnvVars(s.env), Destination: s.dest})
	}

	root := &cli.Command{
		Name:  "keymaster",
		Usage: "a lightweight, agentless SSH access manager",
		Description: `Keymaster centralizes control of authorized_keys files.
Instead of scattering user keys everywhere, Keymaster plants a single
system key per account and uses it as a foothold to rewrite and
version-control access. A database becomes the source of truth.

Running without a subcommand will launch the interactive TUI.`,
		Version: compositeVersion(),
		Flags: append(flags,
			&cli.BoolFlag{Name: "test", Usage: "show the developer test menu in the TUI", Hidden: true, Local: true},
		),
		Action: a.runTUI,
		Commands: []*cli.Command{
			a.configCmd(),
			a.debugCmd(),
			a.showKeysCmd(),
			a.importCmd(),
			a.exportSSHConfigCmd(),
			a.accountCmd(),
			a.keyCmd(),
			a.deployCmd(),
			a.rotateKeyCmd(),
			a.auditCmd(),
			a.transferCmd(),
			a.dbMaintainCmd(),
			a.backupCmd(),
			a.restoreCmd(),
			a.migrateCmd(),
			a.decommissionCmd(),
			versionCmd(),
		},
	}
	for _, sub := range root.Commands {
		setupBefore(sub, a.setup)
	}
	return root
}

// setupBefore makes every command that has an action run before first,
// unless it sets its own Before. Before runs once all flags are parsed.
func setupBefore(cmd *cli.Command, before cli.BeforeFunc) {
	if cmd.Action != nil && cmd.Before == nil {
		cmd.Before = before
	}
	for _, sub := range cmd.Commands {
		setupBefore(sub, before)
	}
}

// resolve applies the config file to every setting not given on the command
// line or in the environment and records where each value came from.
func (a *app) resolve(cmd *cli.Command) error {
	loadErr := a.loader.Check()
	for _, s := range a.settings {
		switch {
		case cmd.IsSet(s.flag):
			a.origins[s.flag] = "command line"
			if v, ok := os.LookupEnv(s.env); ok && v == *s.dest {
				a.origins[s.flag] = "$" + s.env
			}
		default:
			raw, file, ok := a.loader.Lookup(s.key())
			if !ok {
				a.origins[s.flag] = "default"
				continue
			}
			if err := cmd.Set(s.flag, raw); err != nil {
				return fmt.Errorf("%s: %s: %w", file, s.key(), err)
			}
			a.origins[s.flag] = file
		}
	}
	return loadErr
}

// setup prepares a command that needs the configuration: it fails on an
// unusable config, but runs on the remaining layers when the file is not
// valid YAML, so the user can still work and inspect it.
func (a *app) setup(ctx context.Context, cmd *cli.Command) (context.Context, error) {
	if err := a.resolve(cmd); err != nil {
		if !errors.Is(err, config.ErrSyntax) {
			return ctx, err
		}
		log.Errorf("The config is invalid: %v. Run 'keymaster config show' to inspect it.", err)
	}
	if err := a.cfg.Validate(); err != nil {
		return ctx, err
	}
	if !client.AuditFilter(a.cfg.DashboardAuditFilter).Valid() {
		return ctx, fmt.Errorf("%w: dashboard_audit_filter must be one of all, notable, attention, got %q", config.ErrInvalid, a.cfg.DashboardAuditFilter)
	}
	if a.verbose {
		if files := a.loader.Files(); len(files) > 0 {
			log.Infof("using config %s", strings.Join(files, ", "))
		} else {
			log.Info("using config none (defaults)")
		}
	}
	i18n.Init(a.cfg.Language)
	return ctx, nil
}

func (a *app) runTUI(ctx context.Context, cmd *cli.Command) error {
	ctx, err := a.setup(ctx, cmd)
	if err != nil {
		return err
	}
	// The client opens and migrates the database itself.
	logger := stdlog.New(os.Stdout, "[tui] ", stdlog.LstdFlags)
	c, err := bun.NewBunClient(a.cfg, logger, a.auditReferrer())
	if err != nil {
		return fmt.Errorf("failed to initialize TUI client: %w", err)
	}
	defer func() { _ = c.Close(ctx) }()
	return tui.RunWithClient(c, cmd.Bool("test"), client.AuditFilter(a.cfg.DashboardAuditFilter), a.saveDashboardFilter, a.saveLanguage)
}

// settingsPath returns the file that settings changed at runtime are written
// to: the main config file read, or the user's config file.
func (a *app) settingsPath() (string, error) {
	if f := a.loader.File(); f != "" {
		return f, nil
	}
	return config.UserPath()
}

func (a *app) saveLanguage(code string) error {
	path, err := a.settingsPath()
	if err != nil {
		return err
	}
	return config.Set(path, "language", code)
}

func (a *app) saveDashboardFilter(filter client.AuditFilter) error {
	path, err := a.settingsPath()
	if err != nil {
		return err
	}
	return config.Set(path, "dashboard_audit_filter", string(filter))
}

// openClient opens the configured Keymaster client. The caller must close it.
func (a *app) openClient() (client.Client, error) {
	c, err := bun.NewBunClient(a.cfg, stdlog.New(io.Discard, "", 0), a.auditReferrer())
	if err != nil {
		return nil, fmt.Errorf("failed to initialize client: %w", err)
	}
	return c, nil
}

// withClient opens the client, runs fn and closes the client.
func (a *app) withClient(ctx context.Context, fn func(c client.Client) error) error {
	c, err := a.openClient()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close(ctx) }()
	return fn(c)
}

func (a *app) auditReferrer() string {
	referrer := sanitizeAuditReferrer(a.referrer)
	if referrer == "" {
		return "keymaster cli"
	}
	return referrer
}

func sanitizeAuditReferrer(referrer string) string {
	referrer = strings.TrimSpace(referrer)
	if len(referrer) > 255 {
		referrer = referrer[:255]
	}
	return referrer
}

// stdin, stdout and stderr return the streams of the command tree.
func stdin(cmd *cli.Command) io.Reader  { return cmd.Root().Reader }
func stdout(cmd *cli.Command) io.Writer { return cmd.Root().Writer }
func stderr(cmd *cli.Command) io.Writer { return cmd.Root().ErrWriter }

// argsRange accepts between lo and hi positional arguments.
func argsRange(lo, hi int) cli.ArgValidatorFunc {
	return func(_ context.Context, cmd *cli.Command) error {
		n := cmd.Args().Len()
		if n >= lo && n <= hi {
			return nil
		}
		want := fmt.Sprintf("%d", lo)
		switch {
		case hi != lo && lo == 0:
			want = fmt.Sprintf("at most %d", hi)
		case hi != lo:
			want = fmt.Sprintf("%d to %d", lo, hi)
		}
		return fmt.Errorf("%s: accepts %s arg(s), received %d", cmd.FullName(), want, n)
	}
}

func exactArgs(n int) cli.ArgValidatorFunc { return argsRange(n, n) }
