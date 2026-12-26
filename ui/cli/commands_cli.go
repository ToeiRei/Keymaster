// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/buildvars"
)

// cliBuilt reports the subcommands in this build (the nocli tag drops them).
const cliBuilt = true

// registerCLICommands adds the subcommands and their flags to root.
func registerCLICommands(root *cobra.Command) {
	root.AddCommand(debugCmd)

	registerProfileCommands()
	root.AddCommand(profileCmd)

	registerDeviceCommands()
	registerServerCommands()
	registerServeCommand()
	root.AddCommand(serverCmd, serveCmd, deviceCmd)

	root.AddCommand(showKeysCmd, importCmd, exportSSHConfigCmd)

	registerAccountCommands()
	root.AddCommand(accountCmd)

	registerKeyCommands()
	root.AddCommand(keyCmd)

	// tag and rule commands (and the tag subcommands of key and account)
	registerTagCommands()
	root.AddCommand(tagCmd, ruleCmd)

	applyDefaultFlags(deployCmd)
	applyDefaultFlags(auditCmd)
	for _, c := range []*cobra.Command{rotateKeyCmd, probeCmd, dbMaintainCmd, backupCmd, restoreCmd} {
		applyDefaultFlags(c)
	}
	applyDefaultFlags(migrateCmd)
	applyDefaultFlags(decommissionCmd)
	registerOperationCommands()
	registerMaintenanceCommands()
	registerTransferCommands()
	applyDefaultFlags(showKeysCmd)
	applyDefaultFlags(importCmd)
	applyDefaultFlags(exportSSHConfigCmd)
	applyDefaultFlags(debugCmd)
	for _, parent := range []*cobra.Command{accountCmd, keyCmd, tagCmd, ruleCmd} {
		for _, c := range parent.Commands() {
			applyDefaultFlags(c)
		}
	}

	// a lightweight `version` subcommand so users and CI can run `keymaster version`
	versionCmd := &cobra.Command{
		Use:         "version",
		Short:       "Print version",
		Annotations: map[string]string{annotationNoDatabase: "true"},
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("version: %s\n", buildvars.Full)
			if buildvars.Commit != "" {
				fmt.Printf("commit: %s\n", buildvars.Commit)
			}
			if buildvars.Date != "" {
				fmt.Printf("built: %s\n", buildvars.Date)
			}
		},
	}

	root.AddCommand(
		deployCmd,
		rotateKeyCmd,
		probeCmd,
		auditCmd,
		transferCmd,
		dbMaintainCmd,
		backupCmd,
		restoreCmd,
		migrateCmd,
		decommissionCmd,
		versionCmd,
	)
}
