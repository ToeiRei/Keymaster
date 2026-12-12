// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package progresspopup

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/util"
)

func TestCancelProgressWithEscape(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &Model{mode: Bar, title: i18n.RawText("Deploy"), ctx: ctx, ctxCancel: cancel}
	m.Init()
	m.Focus(util.EmptyKeyMap{})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if ctx.Err() != context.Canceled {
		t.Fatal("escape did not cancel the operation")
	}

	func TestLongStatusKeepsCancelVisible(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		m := &Model{mode: Bar, title: i18n.RawText("Deploy"), ctx: ctx, ctxCancel: cancel}
		m.Init()
		m.Focus(util.EmptyKeyMap{})
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
		m.status = i18n.RawText(strings.Repeat("account working\n", 20))
		view := m.View()
		if lipgloss.Height(view) > 10 || !strings.Contains(view, i18n.T("crud.btn_cancel")) || !strings.Contains(view, "...") {
			t.Fatalf("long status obscured cancel: %q", view)
		}
	}
}
