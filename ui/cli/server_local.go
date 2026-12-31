// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli && !noserver

package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/util/ipc"
)

var serverStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show whether the background process runs",
	Long: `Shows whether the background process or 'keymaster serve' runs, and who uses
it. With --check it fails unless 'keymaster serve' runs, for health checks.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		b, err := configuredBackend()
		if err != nil {
			return err
		}
		check, _ := cmd.Flags().GetBool("check")
		s, err := b.status(noStart(cmd.Context()))
		if check && (errors.Is(err, ipc.ErrNotRunning) || err == nil && (!s.Serving || s.Closing)) {
			return errors.New("not serving")
		}
		if errors.Is(err, ipc.ErrNotRunning) {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "not running")
			return nil
		}
		if err != nil {
			return err
		}
		state := "running"
		if s.Serving {
			state = "serving"
		}
		if s.Closing {
			state = "closing"
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s\nversion: %s\npid: %d\nsince: %s\nin use by: %d\n", state, s.Version, s.PID, s.Since.Format(time.RFC3339), s.Sessions)
		return nil
	},
}

var serverStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the background process",
	Long: `Stops the background process if nothing uses it. With --force it stops in any
case: what still runs, such as a deployment, is cancelled first.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		b, err := configuredBackend()
		if err != nil {
			return err
		}
		force, _ := cmd.Flags().GetBool("force")
		stopped, err := b.stop(cmd.Context(), force)
		if errors.Is(err, ipc.ErrNotRunning) {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "not running")
			return nil
		}
		if err != nil {
			return err
		}
		if !stopped {
			if s, err := b.status(noStart(cmd.Context())); err == nil && s.Serving {
				return errors.New("it was started with 'keymaster serve'; end it there, or use --force")
			}
			return errors.New("still in use; close the other windows and commands, or use --force")
		}
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "stopped")
		return nil
	},
}

// configuredEndpoint is where the backend of the configured database listens.
func configuredEndpoint() (endpoint, error) {
	if appConfig.Remote != (config.ConfigRemote{}) {
		return endpoint{}, errors.New("this profile uses a server elsewhere; run this there, or choose another --profile")
	}
	at, err := endpointOf(appConfig.Database)
	if err == nil && at.name == "" {
		err = errors.New("this database has no background process")
	}
	return at, err
}

// configuredBackend is the way to the backend of the configured database.
func configuredBackend() (*backend, error) {
	at, err := configuredEndpoint()
	if err != nil {
		return nil, err
	}
	return newBackend(appConfig, at), nil
}

// registerLocalCommands adds the commands that need a database of our own.
func registerLocalCommands(root *cobra.Command) {
	if serverStopCmd.Flags().Lookup("force") == nil {
		serverStopCmd.Flags().Bool("force", false, "Stop even if it is in use")
		serverStatusCmd.Flags().Bool("check", false, "Fail unless 'keymaster serve' runs")
	}
	serverCmd.AddCommand(serverStatusCmd, serverStopCmd)
	registerServeCommand()
	applyDefaultFlags(migrateCmd)
	root.AddCommand(serveCmd, migrateCmd)
}
