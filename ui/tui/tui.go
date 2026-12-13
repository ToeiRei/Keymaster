// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/tui/views/root"
)

// RunWithClient starts the TUI on an existing client until ctx ends. test
// enables the developer "Test" menu. The callbacks persist settings; nil skips
// saving.
func RunWithClient(ctx context.Context, cm client.Client, test bool, version, databaseType string, dashboardFilter client.AuditFilter, saveFilter func(client.AuditFilter) error, saveLanguage func(code string) error) error {
	_, err := tea.NewProgram(root.New(cm, test, version, databaseType, dashboardFilter, saveFilter, saveLanguage), tea.WithAltScreen(), tea.WithContext(ctx)).Run()
	return err
}
