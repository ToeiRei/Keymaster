// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

func chipLine(h *kittest.Harness) string {
	return strings.TrimRight(strings.Split(ansi.Strip(h.View()), "\n")[0], " ")
}

func TestChipsKeys(t *testing.T) {
	ch := widget.NewChips([]string{"alpha", "beta", "gamma"}, func(s string) string { return s })
	edited := -1
	ch.Edit = func(c *kit.Ctx, i int) tea.Cmd { edited = i; return nil }
	h := kittest.New(t, ch)
	if got := chipLine(h); got != " alpha ×   beta   gamma" {
		t.Fatalf("only the cursor chip shows ×: %q", got)
	}
	h.Press("right")
	h.Press("right")
	h.Press("right")
	if ch.Cursor != 2 {
		t.Fatalf("cursor must stop at the last chip: %d", ch.Cursor)
	}
	h.Press("enter")
	if edited != 2 {
		t.Fatalf("enter should edit the cursor chip: %d", edited)
	}
	h.Press("delete")
	if !slices.Equal(ch.Items, []string{"alpha", "beta"}) || ch.Cursor != 1 {
		t.Fatalf("delete: %v cursor %d", ch.Items, ch.Cursor)
	}
	h.Press("left")
	h.Press("backspace")
	if !slices.Equal(ch.Items, []string{"beta"}) || ch.Cursor != 0 {
		t.Fatalf("backspace: %v cursor %d", ch.Items, ch.Cursor)
	}
}

func TestChipsMouse(t *testing.T) {
	ch := widget.NewChips([]string{"alpha", "beta"}, func(s string) string { return s })
	edited := -1
	ch.Edit = func(c *kit.Ctx, i int) tea.Cmd { edited = i; return nil }
	h := kittest.New(t, ch)
	line := chipLine(h)
	h.Click(strings.Index(line, "beta"), 0)
	if ch.Cursor != 1 || edited != -1 {
		t.Fatalf("a click selects first: cursor %d edited %d", ch.Cursor, edited)
	}
	line = chipLine(h)
	h.Click(strings.Index(line, "beta"), 0)
	if edited != 1 {
		t.Fatalf("a click on the highlighted chip edits it")
	}
	line = chipLine(h)
	h.Click(ansi.StringWidth(line[:strings.Index(line, "×")]), 0)
	if !slices.Equal(ch.Items, []string{"alpha"}) {
		t.Fatalf("click on × should remove: %v", ch.Items)
	}
}

func TestChipsWrap(t *testing.T) {
	ch := widget.NewChips([]string{"alpha", "beta", "gamma"}, func(s string) string { return s })
	root := &sized{ch, 16}
	h := kittest.New(t, root)
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	if !strings.HasPrefix(lines[0], " alpha ×   beta") || !strings.HasPrefix(lines[1], " gamma") {
		t.Fatalf("chips should wrap at 16 columns:\n%s", strings.Join(lines[:3], "\n"))
	}
	h.Click(2, 1)
	if ch.Cursor != 2 {
		t.Fatalf("wrapped chip not clickable: %d", ch.Cursor)
	}
}

// sized renders a component in a fixed width.
type sized struct {
	comp kit.Component
	w    int
}

func (s *sized) Children() []kit.Component          { return []kit.Component{s.comp} }
func (s *sized) FocusedChild() kit.Component        { return s.comp }
func (s *sized) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(s.comp, 0, 0, s.w, h) }
