// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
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
func withClient(cmd *cobra.Command, fn func(c client.Client) error) (err error) {
	c, err := openClient(cmd)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, c.Close(cmd.Context())) }()
	return fn(c)
}
