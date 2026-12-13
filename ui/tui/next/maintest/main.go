// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	bun "github.com/toeirei/keymaster/v2/client/bunrewrite"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/next"
)

func main() {
	if err := run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// run opens the default client and starts the TUI with the developer "Test"
// menu; settings are kept for the session only.
func run() error {
	// The TUI owns the terminal and the database is in memory: drop the
	// client's operational log instead of printing it over the screen.
	slog.SetDefault(slog.New(slog.DiscardHandler))
	cm, err := bun.NewDefaultBunClient("keymaster tui")
	if err != nil {
		return err
	}
	defer func() { _ = cm.Close(context.Background()) }()
	return next.Run(context.Background(), next.Options{Client: cm, Test: true, Version: "dev", Database: "sqlite", Prefs: next.Prefs{Language: i18n.GetLang()}})
}
