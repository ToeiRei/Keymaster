// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/core/guard"
	"github.com/toeirei/keymaster/v2/core/logged"
)

// newClient opens a client on the database cfg names, with locks and
// operational logging. Every client the CLI and the TUI use comes from here.
func newClient(cfg config.Config) (client.Client, error) {
	c, err := core.Open(cfg, cliAuditReferrer())
	if err != nil {
		return nil, err
	}
	return guard.Wrap(logged.Wrap(c)), nil
}

// openClient opens the configured Keymaster client for a command. The caller
// must close it.
func openClient(cmd *cobra.Command) (client.Client, error) {
	c, err := newClient(appConfig)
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
