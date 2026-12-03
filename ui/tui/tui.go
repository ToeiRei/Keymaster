// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui

import (
	"context"
	"log"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/client"
	bun "github.com/toeirei/keymaster/client/bunrewrite"
	"github.com/toeirei/keymaster/ui/tui/views/root"
)

// Run opens the default client and starts the TUI. test enables the developer
// "Test" menu.
func Run(test bool) error {
	logger := log.New(os.Stdout, "[tui] ", log.LstdFlags)
	cm, err := bun.NewDefaultBunClient(logger, "keymaster tui")
	if err != nil {
		return err
	}
	defer func() {
		_ = cm.Close(context.Background())
	}()

	return RunWithClient(cm, test)
}

// RunWithClient starts the TUI on an existing client. test enables the
// developer "Test" menu.
func RunWithClient(cm client.Client, test bool) error {
	_, err := tea.NewProgram(root.New(cm, test),  tea.WithAltScreen()).Run()
	return err
}
