// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/ui/tui/next/crud"
)

func searchable(cfg *config) {
	cfg.Search = true
	cfg.Filters = []crud.Filter[rec]{{Label: i18n.RawText("State"), Options: []crud.FilterOption[rec]{
		{Label: i18n.RawText("all")},
		{Label: i18n.RawText("active"), Match: func(r rec) bool { return r.Active }},
	}}}
}

func three() *store {
	return &store{recs: []rec{{1, "alpha", true}, {2, "beta", false}, {3, "gamma", true}}, next: 3}
}

// click clicks the first occurrence of s on screen.
func click(t *testing.T, h *kittest.Harness, s string) {
	t.Helper()
	for y, l := range strings.Split(ansi.Strip(h.View()), "\n") {
		if before, _, ok := strings.Cut(l, s); ok {
			h.Click(ansi.StringWidth(before), y)
			return
		}
	}
	t.Fatalf("%q not on screen:\n%s", s, ansi.Strip(h.View()))
}

func selectedName(l *crud.List[rec, data, data, int]) string {
	r, _ := l.Selected()
	return r.Name
}

func TestToolbarButtonsKeepFocusOnTable(t *testing.T) {
	h, l, router := setup(t, three(), searchable)
	s := screen(h)
	for _, want := range []string{"[ Create ]", "[ Edit ]", "[ Duplicate ]", "[ Delete ]", "search…", "State: all"} {
		if !strings.Contains(s, want) {
			t.Fatalf("toolbar misses %q:\n%s", want, s)
		}
	}
	click(t, h, "[ Delete ]")
	if h.App.Layers() != 1 || !strings.Contains(screen(h), "delete this Thing") {
		t.Fatalf("delete button did not ask:\n%s", screen(h))
	}
	h.Press("esc")
	h.Press("down")
	if selectedName(l) != "beta" {
		t.Fatalf("focus should be back on the table, selected %q", selectedName(l))
	}
	click(t, h, "[ Edit ]")
	if router.Depth() != 3 {
		t.Fatalf("edit button did not open the page")
	}
}

func TestSearchFiltersAndReturns(t *testing.T) {
	h, l, router := setup(t, three(), searchable)
	h.Press("/")
	h.Type("a")
	if router.Depth() != 2 {
		t.Fatalf("typing in the search must not trigger list keys")
	}
	h.Type("mm")
	if len(l.Visible()) != 1 || selectedName(l) != "gamma" {
		t.Fatalf("search: visible=%v", l.Visible())
	}
	h.Press("enter")
	h.Press("e")
	if router.Depth() != 3 {
		t.Fatalf("enter should return to the table")
	}
	h.Press("esc")
	h.Press("/")
	for range 3 {
		h.Press("backspace")
	}
	h.Press("esc")
	if len(l.Visible()) != 3 || selectedName(l) != "gamma" {
		t.Fatalf("cleared search: visible=%v selected=%q", l.Visible(), selectedName(l))
	}
	h.Press("up")
	if selectedName(l) != "beta" {
		t.Fatalf("esc should return to the table")
	}
}

func TestTabWalksThroughToolbarAndBack(t *testing.T) {
	h, l, _ := setup(t, three(), searchable)
	h.Press("tab")  // create
	h.Press("down") // edit: moves within the toolbar
	if selectedName(l) != "alpha" {
		t.Fatalf("down on a toolbar button must not move the table")
	}
	for range 4 { // duplicate, delete, search, filter
		h.Press("tab")
	}
	h.Press("tab") // leaves the toolbar
	h.Press("down")
	if selectedName(l) != "beta" {
		t.Fatalf("tab past the last element should return to the table")
	}
	h.Press("shift+tab") // filter
	h.Press("enter")
	h.Press("down")
	h.Press("enter")
	if len(l.Visible()) != 2 || !strings.Contains(screen(h), "State: active") {
		t.Fatalf("filter: visible=%v\n%s", l.Visible(), screen(h))
	}
	if selectedName(l) != "gamma" {
		t.Fatalf("a filtered out selection keeps the cursor position, got %q", selectedName(l))
	}
}

func TestFilterByMouse(t *testing.T) {
	h, l, _ := setup(t, three(), searchable)
	click(t, h, "State: all")
	click(t, h, "active")
	if len(l.Visible()) != 2 {
		t.Fatalf("visible=%v", l.Visible())
	}
}

func TestNarrowToolbar(t *testing.T) {
	h, l, router := setup(t, three(), searchable)
	h.Send(tea.WindowSizeMsg{Width: 45, Height: 20})
	lines := strings.Split(screen(h), "\n")
	if !strings.HasPrefix(lines[0], "[ Create ]") || !strings.HasPrefix(lines[1], "> search…") {
		t.Fatalf("45 columns: buttons and search should wrap onto two lines:\n%s", screen(h))
	}
	click(t, h, "[ Delete ]")
	if h.App.Layers() != 1 {
		t.Fatalf("wrapped button not clickable")
	}
	h.Press("esc")

	h.Send(tea.WindowSizeMsg{Width: 35, Height: 20})
	s := screen(h)
	if strings.Contains(s, "[ Create ]") || !strings.Contains(s, "search…") {
		t.Fatalf("35 columns: buttons should hide, search stay:\n%s", s)
	}
	h.Press("tab")
	h.Type("bet")
	if len(l.Visible()) != 1 {
		t.Fatalf("tab should reach the search when buttons are hidden")
	}
	h.Press("esc")

	h.Send(tea.WindowSizeMsg{Width: 20, Height: 20})
	if strings.Contains(screen(h), "search…") {
		t.Fatalf("20 columns: toolbar should hide:\n%s", screen(h))
	}
	h.Press("/")
	h.Press("a")
	if router.Depth() != 3 {
		t.Fatalf("keys must still work without the toolbar")
	}
}

func TestNoToolbarWithoutContent(t *testing.T) {
	s := three()
	h, _, _ := setup(t, s, func(cfg *config) {
		cfg.Create, cfg.Update, cfg.Delete = nil, nil, nil
	})
	if lines := strings.Split(screen(h), "\n"); !strings.HasPrefix(lines[0], "Name") {
		t.Fatalf("read-only list should start with the table:\n%s", screen(h))
	}
}
