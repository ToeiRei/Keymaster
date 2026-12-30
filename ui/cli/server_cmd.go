// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli

package cli

import "github.com/spf13/cobra"

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Show or stop the process that works on the database, set its password",
	Long: `Keymaster starts a background process for the database it works on, so that
several windows and commands can use it at once. It ends by itself a minute
after the last one closed. 'keymaster serve' takes its place and stays, for
devices elsewhere, too.`,
}

func registerServerCommands(root *cobra.Command) {
	serverCmd.AddCommand(serverPasswordCmd, serverAdminCmd)
	registerLocalCommands(root)
	for _, c := range serverCmd.Commands() {
		applyDefaultFlags(c)
	}
	root.AddCommand(serverCmd)
}
