// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v3"
)

func (a *app) debugCmd() *cli.Command {
	return &cli.Command{
		Name:         "debug",
		Usage:        "Dump debug information about config, env, flags and settings",
		ArgValidator: exactArgs(0),
		Before:       a.inspect,
		Action: func(_ context.Context, cmd *cli.Command) error {
			out := stdout(cmd)
			_, _ = fmt.Fprintln(out, "--- KEYMASTER DEBUG ---")
			_, _ = fmt.Fprintln(out, "-- config files --")
			a.printPaths(out)
			if a.loadErr != nil {
				_, _ = fmt.Fprintf(out, "config error: %v\n", a.loadErr)
			}
			_, _ = fmt.Fprintln(out, "-- settings --")
			a.printSettings(out)
			_, _ = fmt.Fprintln(out, "-- flags --")
			for _, c := range cmd.Lineage() {
				for _, f := range c.Flags {
					name := f.Names()[0]
					if c.IsSet(name) {
						_, _ = fmt.Fprintf(out, "%s = %v\n", name, c.Value(name))
					}
				}
			}
			_, _ = fmt.Fprintln(out, "-- environment (KEYMASTER*, CONFIG*) --")
			for _, e := range os.Environ() {
				if strings.HasPrefix(e, "KEYMASTER") || strings.HasPrefix(e, "CONFIG") {
					_, _ = fmt.Fprintln(out, e)
				}
			}
			if wd, err := os.Getwd(); err == nil {
				_, _ = fmt.Fprintf(out, "cwd: %s\n", wd)
			}
			_, _ = fmt.Fprintln(out, "--- END DEBUG ---")
			return nil
		},
	}
}
