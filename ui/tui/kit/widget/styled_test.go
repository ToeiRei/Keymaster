// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPaintKeepsChipsAndHighlightsAround(t *testing.T) {
	sel := lipgloss.NewStyle().Background(lipgloss.Color("#ff0000"))
	chip := lipgloss.NewStyle().Background(lipgloss.Color("#0000ff")).Render(" mine ")
	open, _, _ := strings.Cut(sel.Render("x"), "x")
	got := paint(sel, "a "+chip+" b")
	if ansi.Strip(got) != "a  mine  b" {
		t.Fatalf("text changed: %q", ansi.Strip(got))
	}
	if !strings.Contains(got, chip) {
		t.Fatalf("the chip lost its style: %q", got)
	}
	if after := got[strings.Index(got, chip)+len(chip):]; !strings.HasPrefix(after, open) {
		t.Fatalf("the highlight does not go on after the chip: %q", after)
	}
	if paint(sel, "plain") != sel.Render("plain") {
		t.Fatal("plain text is rendered as usual")
	}
}
