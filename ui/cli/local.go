// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !noserver

package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/core/guard"
	"github.com/toeirei/keymaster/v2/core/logged"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	"github.com/toeirei/keymaster/v2/util/ipc"
)

// serverBuilt reports that this build can open databases (the noserver tag
// leaves only a client of servers).
const serverBuilt = true

// registerBackendCommand adds the command frontends start the backend with;
// every build with a core can be its own.
func registerBackendCommand(root *cobra.Command) { root.AddCommand(newBackendCmd()) }

// openLocal connects to the backend of the database cfg names and starts it
// if there is none.
func openLocal(ctx context.Context, cfg config.Config) (client.Client, error) {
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

// migrateTo copies source into the database dbType/dsn, see [backup.Copy].
func migrateTo(ctx context.Context, source client.Client, dbType, dsn string, opts client.ExportOptions) error {
	target, err := openInProcess(ctx, config.Config{Database: config.ConfigDatabase{Type: dbType, Dsn: dsn}})
	if err != nil {
		return fmt.Errorf("could not open the target database: %w", err)
	}
	closed := false
	defer func() {
		if !closed {
			// Copy panicked
			_ = target.Close(context.WithoutCancel(ctx))
		}
	}()
	err = backup.Copy(ctx, source, target, opts)
	closed = true
	if closeErr := target.Close(context.WithoutCancel(ctx)); closeErr != nil {
		return errors.Join(err, fmt.Errorf("could not close the target database: %w", closeErr))
	}
	return err
}
