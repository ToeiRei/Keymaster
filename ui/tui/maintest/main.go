// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/client"
	bun "github.com/toeirei/keymaster/v2/client/bunrewrite"
	tui "github.com/toeirei/keymaster/v2/ui/tui"
)

func main() {
	if err := run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// run opens the default client and starts the TUI with the developer "Test" menu.
func run() error {
	logger := log.New(os.Stdout, "[tui] ", log.LstdFlags)
	cm, err := bun.NewDefaultBunClient(logger, "keymaster tui")
	if err != nil {
		return err
	}
	defer func() {
		_ = cm.Close(context.Background())
	}()

	return tui.RunWithClient(context.Background(), cm, true, buildvars.Version, "sqlite", client.AuditNotable, nil, nil)
}
