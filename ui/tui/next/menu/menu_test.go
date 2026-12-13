// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package menu_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/next/menu"
)

func TestTruncatesEntries(t *testing.T) {
	h := kittest.New(t, menu.New(menu.Entry("keys", i18n.RawText("Public keys"))))
	h.Send(tea.WindowSizeMsg{Width: 8, Height: 3})
	if s := ansi.Strip(h.View()); !strings.Contains(s, "Public…") {
		t.Fatalf("entry not truncated:\n%s", s)
	}
}
