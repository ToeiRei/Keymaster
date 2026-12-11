// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/urfave/cli/v3"

	"github.com/toeirei/keymaster/v2/ui/cli/config"
)

// noSetup is the Before of commands that work without a usable config.
func noSetup(ctx context.Context, _ *cli.Command) (context.Context, error) { return ctx, nil }

// inspect resolves the settings like setup but never fails, so the config
// can be inspected even when it is broken; the error is kept in loadErr.
func (a *app) inspect(ctx context.Context, cmd *cli.Command) (context.Context, error) {
	a.loadErr = a.resolve(cmd)
	return ctx, nil
}

func (a *app) configCmd() *cli.Command {
	return &cli.Command{
		Name:  "config",
		Usage: "Inspect and create the configuration file",
		Description: `Keymaster reads keymaster.yaml or keymaster.yml from the first of these
directories that has one: the user's config directory, the system directory,
the current directory. --config (or $KEYMASTER_CONFIG) names a file instead.
A .keymaster.yaml in the current directory is merged on top.

Each setting comes from, in rising precedence: its default, the config file,
its environment variable, its command-line flag.`,
		Commands: []*cli.Command{
			{
				Name:         "path",
				Usage:        "Print the config files read, or where they are searched",
				ArgValidator: exactArgs(0),
				Before:       a.inspect,
				Action: func(_ context.Context, cmd *cli.Command) error {
					a.printPaths(stdout(cmd))
					return a.loadErr
				},
			},
			{
				Name:         "show",
				Usage:        "Print the effective settings and where each comes from",
				ArgValidator: exactArgs(0),
				Before:       a.inspect,
				Action: func(_ context.Context, cmd *cli.Command) error {
					a.printSettings(stdout(cmd))
					return a.loadErr
				},
			},
			{
				Name:      "init",
				ArgsUsage: "[file]",
				Usage:     "Write a config file with the default settings",
				Description: `Writes the default settings to the user's config file, to the system
config file with --system, or to the given file. An existing file is only
replaced with --force.`,
				ArgValidator: argsRange(0, 1),
				Before:       noSetup,
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "system", Usage: "Write the system-wide config file"},
					&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "Replace an existing file"},
				},
				Action: func(_ context.Context, cmd *cli.Command) error {
					path, err := initPath(cmd)
					if err != nil {
						return err
					}
					if _, err := os.Stat(path); err == nil && !cmd.Bool("force") {
						return fmt.Errorf("%s already exists; use --force to replace it", path)
					} else if err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
					if err := config.Write(path, config.Default()); err != nil {
						return err
					}
					_, _ = fmt.Fprintf(stdout(cmd), "Config written to %s\n", path)
					return nil
				},
			},
		},
	}
}

// initPath returns the file config init writes.
func initPath(cmd *cli.Command) (string, error) {
	switch {
	case cmd.Args().Present() && cmd.Bool("system"):
		return "", errors.New("give either a file or --system")
	case cmd.Args().Present():
		return cmd.Args().First(), nil
	case cmd.Bool("system"):
		return config.SystemPath(), nil
	default:
		return config.UserPath()
	}
}

func (a *app) printPaths(out io.Writer) {
	if files := a.loader.Files(); len(files) > 0 {
		for _, f := range files {
			_, _ = fmt.Fprintln(out, f)
		}
		return
	}
	_, _ = fmt.Fprintln(out, "No config file found. Searched:")
	if a.cfgPath != "" {
		_, _ = fmt.Fprintf(out, "  %s\n", a.cfgPath)
		return
	}
	for _, dir := range a.dirs {
		for _, name := range config.DefaultNames {
			_, _ = fmt.Fprintf(out, "  %s\n", filepath.Join(dir, name))
		}
	}
}

func (a *app) printSettings(out io.Writer) {
	for _, s := range a.settings {
		_, _ = fmt.Fprintf(out, "%s: %s  # %s\n", s.key(), *s.dest, a.origins[s.flag])
	}
}
