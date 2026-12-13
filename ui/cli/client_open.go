// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdlog "log"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	bun "github.com/toeirei/keymaster/v2/client/bunrewrite"
)

// openClient opens the configured Keymaster client for a command. The caller
// must close it.
func openClient(cmd *cobra.Command) (client.Client, error) {
	c, err := bun.NewBunClient(appConfig, stdlog.New(io.Discard, "", 0), cliAuditReferrer())
	if err != nil {
		return nil, fmt.Errorf("failed to initialize client: %w", err)
	}
	return c, nil
}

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
