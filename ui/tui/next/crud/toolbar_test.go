// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud_test

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/ui/tui/next/crud"
)

func searchable(cfg *config) {
	cfg.Search = true
	cfg.Filters = []crud.Filter[rec]{stateFilter()}
}

func stateFilter() crud.Filter[rec] {
	return crud.OptionFilter(i18n.RawText("State"),
		crud.FilterOption[rec]{Label: i18n.RawText("active"), Match: func(r rec) bool { return r.Active }},
		crud.FilterOption[rec]{Label: i18n.RawText("idle"), Match: func(r rec) bool { return !r.Active }},
	)
}

type nameFilter struct {
	Text string `form:"text"`
}

func twoFilters(cfg *config) {
	cfg.Search = true
	cfg.Filters = []crud.Filter[rec]{
		stateFilter(),
		crud.FormFilter(i18n.RawText("Name contains"), func() []form.Row {
			return []form.Row{form.Item("text", form.NewText(i18n.RawText("Text"), nil))}
		}, func(d nameFilter) (string, func(rec) bool, error) {
			if d.Text == "" {
				return "", nil, errors.New("text required")
			}
			return "name ~ " + d.Text, func(r rec) bool { return strings.Contains(r.Name, d.Text) }, nil
		}).Repeatable(),
	}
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
	for _, want := range []string{"[ Create ]", "[ Edit ]", "[ Duplicate ]", "[ Delete ]", "search…", "[ + Filter ]"} {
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
	h.Press("enter")     // one kind: straight to its options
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
	click(t, h, "[ + Filter ]")
	click(t, h, "idle")
	if len(l.Visible()) != 1 || !strings.Contains(screen(h), "State: idle") {
		t.Fatalf("visible=%v\n%s", l.Visible(), screen(h))
	}
	click(t, h, "State: idle") // select
	click(t, h, "×")
	if len(l.Visible()) != 3 || strings.Contains(screen(h), "State:") {
		t.Fatalf("click on × should remove the filter:\n%s", screen(h))
	}
}

func TestFilterChipsAddEditRemove(t *testing.T) {
	h, l, router := setup(t, three(), twoFilters)
	click(t, h, "[ + Filter ]")
	click(t, h, "Name contains")
	h.Type("et")
	h.Press("ctrl+s")
	if len(l.Visible()) != 1 || !strings.Contains(screen(h), "name ~ et") {
		t.Fatalf("form filter: visible=%v\n%s", l.Visible(), screen(h))
	}
	h.Press("enter") // still on [+]: add another one
	h.Press("down")  // Name
	h.Press("enter")
	h.Type("a")
	h.Press("ctrl+s")
	if !strings.Contains(screen(h), "name ~ et   name ~ a") || len(l.Visible()) != 1 {
		t.Fatalf("repeatable filter:\n%s", screen(h))
	}

	h.Press("left") // name ~ a
	h.Press("left") // name ~ et
	h.Press("enter")
	if !strings.Contains(screen(h), "> et") {
		t.Fatalf("edit should prefill the form:\n%s", screen(h))
	}
	h.Press("backspace")
	h.Press("backspace")
	h.Type("mm")
	h.Press("ctrl+s")
	if !strings.Contains(screen(h), "name ~ mm") || len(l.Visible()) != 1 || l.Visible()[0].Name != "gamma" {
		t.Fatalf("edited filter: visible=%v\n%s", l.Visible(), screen(h))
	}

	h.Press("delete")
	h.Press("delete")
	if h.App.Layers() != 0 || len(l.Records()) != 3 || len(l.Visible()) != 3 {
		t.Fatalf("del on a chip removes the filter, not a record: layers=%d records=%d\n%s", h.App.Layers(), len(l.Records()), screen(h))
	}
	if router.Depth() != 2 {
		t.Fatalf("depth %d", router.Depth())
	}
}

func TestFilterOnceEditsActive(t *testing.T) {
	h, l, _ := setup(t, three(), twoFilters)
	click(t, h, "[ + Filter ]")
	h.Press("enter") // State
	h.Press("enter") // active
	click(t, h, "[ + Filter ]")
	h.Press("enter") // State again: edits, so idle can be picked
	click(t, h, "idle")
	s := screen(h)
	if strings.Count(s, "State:") != 1 || !strings.Contains(s, "State: idle") || len(l.Visible()) != 1 {
		t.Fatalf("adding a filter again should edit it:\n%s", s)
	}
}

func TestFormFilterError(t *testing.T) {
	h, l, _ := setup(t, three(), twoFilters)
	click(t, h, "[ + Filter ]")
	click(t, h, "Name contains")
	h.Press("ctrl+s")
	if !strings.Contains(screen(h), "text required") {
		t.Fatalf("build error should show:\n%s", screen(h))
	}
	h.Press("enter") // ok
	h.Press("esc")   // cancel the form
	if h.App.Layers() != 0 || len(l.Visible()) != 3 || strings.Contains(screen(h), "name ~") {
		t.Fatalf("cancel adds nothing:\n%s", screen(h))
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
	if lines := strings.Split(screen(h), "\n"); !strings.HasPrefix(lines[0], " Name") {
		t.Fatalf("read-only list should start with the table:\n%s", screen(h))
	}
}
