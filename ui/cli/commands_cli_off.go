// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build nocli

package cli

import "github.com/spf13/cobra"

// cliBuilt reports the subcommands in this build (the nocli tag drops them).
const cliBuilt = false

func registerCLICommands(*cobra.Command) {}
