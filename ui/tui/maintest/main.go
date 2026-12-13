// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package main

import (
	"context"
	"fmt"
	"log/slog"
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
	// The TUI owns the terminal and the database is in memory: drop the
	// client's operational log instead of printing it over the screen.
	slog.SetDefault(slog.New(slog.DiscardHandler))
	cm, err := bun.NewDefaultBunClient("keymaster tui")
	if err != nil {
		return err
	}
	defer func() {
		_ = cm.Close(context.Background())
	}()

	return tui.RunWithClient(context.Background(), cm, true, buildvars.Version, "sqlite", client.AuditNotable, nil, nil)
}
