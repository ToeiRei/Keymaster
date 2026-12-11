// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/client"
	"github.com/toeirei/keymaster/ui/tui/views/root"
)

// RunWithClient starts the TUI on an existing client. test enables the
// developer "Test" menu.
func RunWithClient(cm client.Client, test bool) error {
	_, err := tea.NewProgram(root.New(cm, test), tea.WithAltScreen()).Run()
	return err
}
