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
	"log"
	"os"

	"github.com/toeirei/keymaster/v2/ui/cli"
)

// main is the entrypoint for the Keymaster CLI.
func main() {
	if err := cli.Execute(); err != nil {
		log.Printf("Keymaster CLI error: %v", err)
		os.Exit(1)
	}
}
