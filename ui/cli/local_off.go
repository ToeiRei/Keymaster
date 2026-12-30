// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build noserver

package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
)

// serverBuilt reports that this build can open databases (the noserver tag
// leaves only a client of servers).
const serverBuilt = false

var errClientOnly = errors.New("this build of Keymaster works with a server only. Add yours with 'keymaster profile add <name> --server https://...', or use the full build for a database of your own")

func registerBackendCommand(*cobra.Command) {}

func registerLocalCommands(*cobra.Command) {}

func openLocal(context.Context, config.Config) (client.Client, error) { return nil, errClientOnly }

func migrateTo(context.Context, client.Client, string, string, client.ExportOptions) error {
	return errClientOnly
}
