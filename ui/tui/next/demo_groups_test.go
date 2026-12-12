// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package next

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
)

func TestDemoGroups(t *testing.T) {
	d := newDemoGroups()
	h := kittest.New(t, d)
	view := ansi.Strip(h.View())
	for _, want := range []string{
		"[ ] ▾ Prod", "[ ] │ ▾ web", "[ ] │ │ web-1", "[ ] │ ▾ backup",
		"[ ] ▾ No environment", "[ ] │ ▾ untagged", "[ ] │ │ build",
		"    Host", "[ ]   ▾ backup",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q:\n%s", want, view)
		}
	}
	h.Press("space")
	h.Press("enter")
	if h.App.Layers() != 1 || !strings.Contains(ansi.Strip(h.View()), "web-1, web-2, db-1") {
		t.Fatalf("activating the checked group:\n%s", ansi.Strip(h.View()))
	}
	h.Press("esc")
	h.Press("tab")
	h.Press("space")
	if d.table.CheckedCount() != 3 || d.list.CheckedCount() != 3 {
		t.Fatalf("checked: list %d table %d", d.list.CheckedCount(), d.table.CheckedCount())
	}
}
