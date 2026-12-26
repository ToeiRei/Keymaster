// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/core/guard"
	"github.com/toeirei/keymaster/v2/core/logged"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	"github.com/toeirei/keymaster/v2/util/ipc"
)

// newClient connects to the backend of the database cfg names and starts it if
// there is none, or logs in to the server of the profile. Every client of the frontends comes from here.
func newClient(ctx context.Context, cfg config.Config) (client.Client, error) {
	if cfg.Remote != (config.ConfigRemote{}) {
		return connectServer(ctx, cfg.Remote)
	}
	at, err := endpointOf(cfg.Database)
	if err != nil {
		return nil, err
	}
	switch mode := os.Getenv(envBackend); mode {
	case "":
		if at.name != "" {
			return connectBackend(ctx, cfg, at)
		}
	case "inprocess":
	default:
		return nil, fmt.Errorf("unknown %s %q: leave it empty or set it to inprocess", envBackend, mode)
	}
	return openInProcess(ctx, cfg)
}

// openInProcess opens the database cfg names in this process, once a backend
// that nobody uses anymore let go of it.
func openInProcess(ctx context.Context, cfg config.Config) (client.Client, error) {
	if at, err := endpointOf(cfg.Database); err == nil && at.name != "" {
		if _, err := newBackend(cfg, at).stop(ctx, false); err != nil && !errors.Is(err, ipc.ErrNotRunning) {
			// opening the database shows whether it matters
			slog.Debug("cannot stop the idle backend", "error_category", errcat.Of(err))
		}
	}
	_, c, err := openCore(cfg)
	return c, err
}

// openCore opens the database cfg names, with locks and operational logging.
func openCore(cfg config.Config) (*core.Core, client.Client, error) {
	c, err := core.Open(cfg, cliAuditReferrer())
	if errors.Is(err, client.ErrLocked) {
		err = fmt.Errorf("%w. To share it, run 'keymaster serve' where it is in use and connect with a server profile", err)
	}
	if err != nil {
		return nil, nil, err
	}
	return c, guard.Wrap(logged.Wrap(c)), nil
}

// openClient opens the configured Keymaster client for a command. The caller
// must close it.
func openClient(cmd *cobra.Command) (client.Client, error) {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	c, err := newClient(ctx, appConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize client: %w", err)
	}
	return c, nil
}

// cliAuditReferrer is the referrer audit entries record: --referrer or "keymaster cli".
func cliAuditReferrer() string {
	referrer := sanitizeAuditReferrer(auditReferrer)
	if referrer == "" {
		return "keymaster cli"
	}
	return referrer
}

// withClient opens the client for a command, runs fn and closes the client.
func withClient(cmd *cobra.Command, fn func(c client.Client) error) error {
	c, err := openClient(cmd)
	if err != nil {
		return err
	}
	closed := false
	defer func() {
		if !closed {
			// fn panicked
			_ = closeClient(cmd, c)
		}
	}()
	err = fn(c)
	closed = true
	return errors.Join(err, closeClient(cmd, c))
}

// closeClient closes c even when a signal cancelled the command, so that it
// releases the database lock.
func closeClient(cmd *cobra.Command, c client.Client) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	return c.Close(context.WithoutCancel(ctx))
}
