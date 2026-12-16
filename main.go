// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Command-line entrypoint for Keymaster.
//
// Usage:
//
//	go run . [flags]
//	./keymaster [flags]
//
// This launches the Keymaster CLI. See --help for options.
package main

import (
	"os"

	"github.com/toeirei/keymaster/v2/ui/cli"
)

// main is the entrypoint for the Keymaster CLI.
func main() {
	// cobra has already printed the error.
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
