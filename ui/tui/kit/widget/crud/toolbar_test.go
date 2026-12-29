// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud_test

import (
	"errors"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

func stateFilter() crud.Filter[rec] {
	return crud.OptionFilter(i18n.RawText("State"),
		crud.FilterOption[rec]{Label: i18n.RawText("active"), Match: func(r rec) bool { return r.Active }},
		crud.FilterOption[rec]{Label: i18n.RawText("idle"), Match: func(r rec) bool { return !r.Active }},
	)
}

func searchable(l *list) { l.Search().Filters(stateFilter()) }

type nameFilter struct {
	Text string `form:"text"`
}

func twoFilters(l *list) {
	l.Search().Filters(
		stateFilter(),
		crud.FormFilter(i18n.RawText("Name contains"), func() []form.Part {
			return []form.Part{form.NewText("text", i18n.RawText("Text"))}
		}, func(d nameFilter) (string, func(rec) bool, error) {
			if d.Text == "" {
				return "", nil, errors.New("text required")
			}
			return "name ~ " + d.Text, func(r rec) bool { return strings.Contains(r.Name, d.Text) }, nil
		}).Repeatable(),
	)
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

func lastLine(h *kittest.Harness) string {
	ls := strings.Split(strings.TrimRight(screen(h), "\n "), "\n")
	return ls[len(ls)-1]
}

func TestActionRowBelowTheTable(t *testing.T) {
	h, l, router := setup(t, three(), searchable)
	row := lastLine(h)
	for _, want := range []string{"[ Create ]", "[ Edit ]", "[ Duplicate ]", "[ Delete ]"} {
		if !strings.Contains(row, want) {
			t.Fatalf("action row misses %q: %q", want, row)
		}
	}
	if !strings.Contains(strings.Split(screen(h), "\n")[0], "search…") {
		t.Fatalf("search should be on top:\n%s", screen(h))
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

func TestActionButtonsFollowTheSelection(t *testing.T) {
	h, _, router := setup(t, three(), func(l *list) { l.Multi() })
	h.Press("space")
	h.Press("down")
	h.Press("space")
	if !strings.Contains(lastLine(h), "2 selected") {
		t.Fatalf("counter: %q", lastLine(h))
	}
	click(t, h, "[ Edit ]")
	if router.Depth() != 2 {
		t.Fatalf("a disabled edit button opened the page")
	}
	click(t, h, "[ Delete ]")
	if h.App.Layers() != 1 || !strings.Contains(screen(h), "delete 2 Things") {
		t.Fatalf("delete button:\n%s", screen(h))
	}
}

func TestEmptyListOffersOnlyCreate(t *testing.T) {
	h, _, router := setup(t, &store{})
	h.Press("tab")
	h.Press("enter")
	if router.Depth() != 3 {
		t.Fatalf("tab should reach create, the only enabled button")
	}
	if strings.Contains(helpKeys(h), "del") {
		t.Fatalf("delete offered on an empty list: %q", helpKeys(h))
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

func TestTabWalksTableBarRow(t *testing.T) {
	h, l, router := setup(t, three(), searchable)
	h.Press("tab") // search
	h.Type("x")
	h.Press("backspace")
	h.Press("tab")  // filter
	h.Press("tab")  // create
	h.Press("tab")  // edit
	h.Press("down") // duplicate: moves within the row
	if selectedName(l) != "alpha" {
		t.Fatalf("down on a button must not move the table")
	}
	for range 2 { // delete, back to the table
		h.Press("tab")
	}
	h.Press("down")
	if selectedName(l) != "beta" {
		t.Fatalf("tab past the last button should return to the table")
	}
	h.Press("shift+tab") // delete
	h.Press("shift+tab") // duplicate
	h.Press("enter")
	if router.Depth() != 3 {
		t.Fatalf("shift+tab should walk the action row backwards")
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
		t.Fatalf("remove: visible=%v\n%s", l.Visible(), screen(h))
	}
}

func TestFilterChipsAddEditRemove(t *testing.T) {
	h, l, _ := setup(t, three(), twoFilters)
	h.Press("tab")
	h.Press("tab") // filter button
	h.Press("enter")
	h.Press("down") // Name contains
	h.Press("enter")
	h.Type("e")
	h.Press("ctrl+s")
	if names(l.Visible()) != "beta" || !strings.Contains(screen(h), "name ~ e") {
		t.Fatalf("form filter: %q\n%s", names(l.Visible()), screen(h))
	}
	h.Press("left") // the chip
	h.Press("enter")
	h.Press("backspace")
	h.Type("mm")
	h.Press("ctrl+s")
	if names(l.Visible()) != "gamma" {
		t.Fatalf("edited filter: %q\n%s", names(l.Visible()), screen(h))
	}
	h.Press("delete")
	if len(l.Visible()) != 3 {
		t.Fatalf("removed filter: %q", names(l.Visible()))
	}
}

func TestFilterOnceEditsActive(t *testing.T) {
	h, l, _ := setup(t, three(), searchable)
	click(t, h, "[ + Filter ]")
	click(t, h, "active")
	click(t, h, "[ + Filter ]")
	click(t, h, "idle")
	if strings.Count(screen(h), "State:") != 1 || names(l.Visible()) != "beta" {
		t.Fatalf("second add should edit:\n%s", screen(h))
	}
}

func TestFormFilterError(t *testing.T) {
	h, _, _ := setup(t, three(), twoFilters)
	click(t, h, "[ + Filter ]")
	click(t, h, "Name contains")
	h.Press("ctrl+s")
	if h.App.Layers() != 2 || !strings.Contains(screen(h), "text required") {
		t.Fatalf("error: layers=%d\n%s", h.App.Layers(), screen(h))
	}
}

func TestNarrowAndSmall(t *testing.T) {
	h, l, _ := setup(t, three(), searchable)
	h.Send(tea.WindowSizeMsg{Width: 30, Height: 24})
	if sc := screen(h); strings.Contains(sc, "[ Create ]") || !strings.Contains(sc, "search…") {
		t.Fatalf("narrow: buttons should go, the bar stay:\n%s", sc)
	}
	h.Press("down")
	h.Press("e")
	if !strings.Contains(screen(h), "> beta") {
		t.Fatalf("keys should still work without buttons:\n%s", screen(h))
	}
	h.Press("esc")
	h.Send(tea.WindowSizeMsg{Width: 80, Height: 4})
	if sc := screen(h); strings.Contains(sc, "search…") || strings.Contains(sc, "[ Create ]") || !strings.Contains(sc, "beta") {
		t.Fatalf("small: only the table should stay:\n%s", sc)
	}
	_ = l
}

func TestNoBarWithoutContent(t *testing.T) {
	h, _, _ := setup(t, three())
	if first, _, _ := strings.Cut(screen(h), "\n"); !strings.HasPrefix(first, " Name") {
		t.Fatalf("no bar expected, first line %q", first)
	}
}

func sortableColumns() []widget.Column[rec] {
	name := nameColumn()
	name.Compare = widget.CompareText(func(r rec) string { return r.Name })
	state := widget.Column[rec]{Title: i18n.RawText("State"), Size: layout.Fixed(6), Value: func(r rec) string {
		if r.Active {
			return "on"
		}
		return "off"
	}, Compare: widget.CompareBool(func(r rec) bool { return r.Active })}
	return []widget.Column[rec]{name, state}
}

func TestViewOptions(t *testing.T) {
	var got []rec
	byState := func(r rec) []widget.GroupKey {
		key := "off"
		if r.Active {
			key = "on"
		}
		return []widget.GroupKey{{Key: key, Title: i18n.RawText("state " + key)}}
	}
	h, l, _ := setup(t, three(), func(l *list) {
		l.Columns(sortableColumns()...).
			HideableColumns(1).
			Groupings(crud.GroupBy(i18n.RawText("State"), byState)).
			Actions(crud.Many(nil, binding("x"), func(c *kit.Ctx, rs []rec) tea.Cmd { got = rs; return nil }))
	})
	click(t, h, "[ View ]")
	sc := screen(h)
	for _, want := range []string{"Group by", "Columns"} {
		if !strings.Contains(sc, want) {
			t.Fatalf("view options miss %q:\n%s", want, sc)
		}
	}
	if strings.Contains(sc, "Sort") {
		t.Fatalf("sorting belongs to the table header:\n%s", sc)
	}
	h.Press("esc")
	h.Press("S") // sort descending by Name
	h.Press("o")
	h.Press("right") // group by State
	h.Press("tab")
	h.Press("space") // hide State
	h.Press("ctrl+s")
	sc = screen(h)
	if h.App.Layers() != 0 || !strings.Contains(sc, "state on") || strings.Contains(sc, " State") || !strings.Contains(sc, "Name ▼") {
		t.Fatalf("view not applied or sort lost:\n%s", sc)
	}
	h.Press("home") // the cursor kept alpha; go to the first group row
	h.Press("x")
	if names(got) != "gamma,alpha" {
		t.Fatalf("first group row: %q\n%s", names(got), sc)
	}

	h.Press("o")
	h.Press("tab")
	h.Press("space") // show State again
	h.Press("ctrl+s")
	if sc := screen(h); !strings.Contains(sc, " State") || !strings.Contains(sc, "Name ▼") {
		t.Fatalf("column not shown again:\n%s", screen(h))
	}
	_ = l
}

func TestActionRowWrapsWhenThereIsRoom(t *testing.T) {
	h, _, router := setup(t, three(), func(l *list) {
		l.Multi().Actions(crud.Always[rec](i18n.RawText("Something else"), key.Binding{}, func(*kit.Ctx) tea.Cmd { return nil }))
	})
	h.Send(tea.WindowSizeMsg{Width: 64, Height: 24})
	h.Press("space")
	lines := strings.Split(screen(h), "\n")
	if len(lines) != 24 || !strings.Contains(lines[22], "[ Create ]") || !strings.Contains(lines[23], "[ Something else ]") || !strings.HasPrefix(lines[23], "1 selected") {
		t.Fatalf("the row should wrap:\n%s", screen(h))
	}
	click(t, h, "[ Create ]")
	if router.Depth() != 3 {
		t.Fatal("a wrapped button does not work")
	}
	h.Press("esc")
	h.Send(tea.WindowSizeMsg{Width: 64, Height: 10})
	if s := screen(h); strings.Contains(s, "[ Create ]") {
		t.Fatalf("a low list should keep its lines for the table:\n%s", s)
	}
}
