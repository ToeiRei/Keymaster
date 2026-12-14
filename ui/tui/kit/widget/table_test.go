// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

func squares() *widget.Table[int] {
	return widget.NewTable(
		widget.Column[int]{Title: i18n.RawText("N"), Size: layout.Fixed(3), Value: func(i int) string { return fmt.Sprint(i) }},
		widget.Column[int]{Title: i18n.RawText("Square"), Value: func(i int) string { return fmt.Sprint(i * i) }},
	)
}

func TestTableScrollsAndClickMovesCursor(t *testing.T) {
	tb := squares()
	tb.SetItems([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 20, Height: 4})
	h.Press("G")
	ls := lines(h)
	if !strings.HasPrefix(ls[0], " N   Square") || !strings.HasPrefix(ls[3], " 9   81") {
		t.Fatalf("table:\n%s", strings.Join(ls, "\n"))
	}
	h.Click(1, 1)
	if r, _ := tb.Current(); r != 7 {
		t.Fatalf("click moved to %d", r)
	}
}

func TestTableMultiWithGroups(t *testing.T) {
	var picked []int
	tb := squares().
		Multi(true).
		OnActivate(func(c *kit.Ctx, items []int) tea.Cmd { picked = items; return nil }).
		Groups(func(i int) []widget.GroupKey {
			if i%2 == 0 {
				return []widget.GroupKey{{Key: "even", Title: i18n.RawText("Even")}}
			}
			return []widget.GroupKey{{Key: "odd", Title: i18n.RawText("Odd")}}
		})
	tb.SetItems([]int{1, 2, 3, 4})
	h := kittest.New(t, tb)
	wantRows(t, h, "table",
		"    N   Square",
		"[ ] ▾ Odd",
		"[ ] 1   1",
		"[ ] 3   9",
		"[ ] ▾ Even",
		"[ ] 2   4",
		"[ ] 4   16",
	)
	h.Click(1, 4)
	wantRows(t, h, "group box", "    N   Square", "[ ] ▾ Odd", "[ ] 1   1", "[ ] 3   9", "[x] ▾ Even")
	h.Click(8, 3)
	if fmt.Sprint(picked) != "[3]" {
		t.Fatalf("click on a row title: %v", picked)
	}
	h.Press("enter")
	if fmt.Sprint(picked) != "[2 4]" {
		t.Fatalf("enter: %v", picked)
	}
}

func TestDisabledTableIgnoresInput(t *testing.T) {
	tb := widget.NewTable(widget.Column[string]{Title: i18n.RawText("Name"), Value: str})
	tb.SetItems([]string{"a", "b"})
	tb.Disabled = true
	h := kittest.New(t, tb)
	h.Press("down")
	h.View()
	h.Click(1, 2)
	if r, _ := tb.Current(); r != "a" {
		t.Fatalf("disabled table moved: %q", r)
	}
}

type person struct {
	name string
	age  int
	note string
}

func people() *widget.Table[person] {
	tb := widget.NewTable(
		widget.Column[person]{Title: i18n.RawText("Name"), Size: layout.Fixed(6), Value: func(p person) string { return p.name }, Compare: widget.CompareText(func(p person) string { return p.name })},
		widget.Column[person]{Title: i18n.RawText("Age"), Size: layout.Fixed(4), Value: func(p person) string { return fmt.Sprint(p.age) }, Compare: widget.CompareBy(func(p person) int { return p.age })},
		widget.Column[person]{Title: i18n.RawText("Note"), Value: func(p person) string { return p.note }},
	)
	tb.SetItems([]person{{"bob", 30, "x"}, {"Alice", 40, "y"}, {"carl", 20, "z"}})
	return tb
}

// firstWords returns the first word of each row below the header.
func firstWords(h *kittest.Harness) string {
	var ns []string
	for _, l := range lines(h)[1:] {
		if f := strings.Fields(strings.TrimLeft(l, "[ ]x")); len(f) > 0 {
			ns = append(ns, f[0])
		}
	}
	return strings.Join(ns, " ")
}

func wantOrder(t *testing.T, h *kittest.Harness, step, want string) {
	t.Helper()
	if got := firstWords(h); got != want {
		t.Fatalf("%s: rows %q, want %q\n%s", step, got, want, strings.Join(lines(h), "\n"))
	}
}

func TestTableHeaderClickCyclesSort(t *testing.T) {
	tb := people()
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 30, Height: 6})
	wantOrder(t, h, "unsorted", "bob Alice carl")
	h.Click(2, 0)
	wantRows(t, h, "asc header", " Name ▲ Age  Note")
	wantOrder(t, h, "name asc", "Alice bob carl")
	h.Click(2, 0)
	wantRows(t, h, "desc header", " Name ▼ Age  Note")
	wantOrder(t, h, "name desc", "carl bob Alice")
	h.Click(2, 0)
	wantRows(t, h, "unsorted header", " Name   Age  Note")
	wantOrder(t, h, "unsorted again", "bob Alice carl")
	h.Click(14, 0)
	if col, _ := tb.Sorted(); col != -1 {
		t.Fatalf("column without Compare sorted: %d", col)
	}
	h.Click(9, 0)
	wantOrder(t, h, "age asc", "carl bob Alice")
}

func TestTableSortKeys(t *testing.T) {
	tb := people()
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 30, Height: 6})
	if ks := helpKeys(h); !strings.Contains(ks, "s") || !strings.Contains(ks, "S") {
		t.Fatalf("help: %s", ks)
	}
	h.Press("s")
	wantOrder(t, h, "name asc", "Alice bob carl")
	h.Press("s")
	if col, dir := tb.Sorted(); col != 1 || dir != widget.SortAsc {
		t.Fatalf("s twice: %d %d", col, dir)
	}
	wantOrder(t, h, "age asc", "carl bob Alice")
	h.Press("s")
	wantOrder(t, h, "unsorted after asc", "bob Alice carl")
	h.Press("S")
	wantOrder(t, h, "name desc", "carl bob Alice")
	h.Press("S")
	wantOrder(t, h, "age desc", "Alice bob carl")
	h.Press("s")
	if col, dir := tb.Sorted(); col != 1 || dir != widget.SortAsc {
		t.Fatalf("s on age desc turns it: %d %d", col, dir)
	}
	h.Press("S")
	h.Press("S")
	wantOrder(t, h, "unsorted after desc", "bob Alice carl")
}

func TestTableSortKeepsChecksCursorAndItems(t *testing.T) {
	tb := people().Multi(true)
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 30, Height: 6})
	h.Press("space")
	h.Press("down")
	tb.SortBy(0, widget.SortAsc)
	if p, _ := tb.Current(); p.name != "Alice" {
		t.Fatalf("cursor moved to %q", p.name)
	}
	if got := tb.Checked(); len(got) != 1 || got[0].name != "bob" {
		t.Fatalf("checked %v", got)
	}
	tb.SetItems([]person{{"dora", 50, ""}, {"bob", 30, ""}, {"Alice", 40, ""}})
	wantOrder(t, h, "new items", "Alice bob dora")
}

func TestTableSortWithinGroups(t *testing.T) {
	tb := widget.NewTable(
		widget.Column[int]{Title: i18n.RawText("N"), Size: layout.Fixed(3), Value: func(i int) string { return fmt.Sprint(i) }, Compare: widget.CompareBy(func(i int) int { return i })},
	).Groups(func(i int) []widget.GroupKey {
		if i%2 == 0 {
			return []widget.GroupKey{{Key: "even", Title: i18n.RawText("Even")}}
		}
		return []widget.GroupKey{{Key: "odd", Title: i18n.RawText("Odd")}}
	}).SortBy(0, widget.SortDesc)
	tb.SetItems([]int{1, 2, 3, 4})
	h := kittest.New(t, tb)
	wantRows(t, h, "groups", " N ▼", " ▾ Odd", " 3", " 1", " ▾ Even", " 4", " 2")
}

func TestCompareBool(t *testing.T) {
	type flag struct {
		name string
		on   bool
	}
	tb := widget.NewTable(
		widget.Column[flag]{Title: i18n.RawText("Name"), Value: func(f flag) string { return f.name }},
		widget.Column[flag]{Title: i18n.RawText("On"), Size: layout.Fixed(5), Value: func(f flag) string { return fmt.Sprint(f.on) }, Compare: widget.CompareBool(func(f flag) bool { return f.on })},
	)
	tb.SetItems([]flag{{"a", true}, {"b", false}, {"c", true}, {"d", false}})
	h := kittest.New(t, tb)
	h.Press("s")
	wantOrder(t, h, "false first", "b d a c")
	h.Press("S")
	wantOrder(t, h, "true first", "a c b d")
}

func TestDisabledTableIgnoresHeaderClick(t *testing.T) {
	tb := people()
	tb.Disabled = true
	h := kittest.New(t, tb)
	h.View()
	h.Click(2, 0)
	if col, _ := tb.Sorted(); col != -1 {
		t.Fatalf("disabled table sorted by %d", col)
	}
}

func TestTableCellChipsLineUp(t *testing.T) {
	chip := func(st *theme.Styles, s string) string { return st.ColorChip("blue").Render(s) }
	tb := widget.NewTable(
		widget.Column[string]{Title: i18n.RawText("Tag"), Size: layout.Fixed(8), Value: func(s string) string { return s },
			Cell: func(st *theme.Styles, s string) string { return chip(st, s) }},
		widget.Column[string]{Title: i18n.RawText("Also"), Size: layout.Fixed(8), Value: func(s string) string { return s },
			Cell: func(st *theme.Styles, s string) string { return chip(st, s) }},
		widget.Column[string]{Title: i18n.RawText("Plain"), Value: func(s string) string { return s }},
	)
	tb.SetItems([]string{"mine", "ab"})
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 40, Height: 4})
	ls := lines(h)
	for _, col := range []struct{ title, value string }{{"Tag", "mine"}, {"Also", "mine"}, {"Plain", "mine"}} {
		head := strings.Index(ls[0], col.title)
		at := strings.Index(ls[1][head:], col.value)
		if at != 0 {
			t.Fatalf("%s: the value does not start under its title:\n%s", col.title, strings.Join(ls, "\n"))
		}
	}
	if !strings.Contains(h.View(), "\x1b[") {
		t.Fatal("cells are not styled")
	}
}

func TestTableColumnsFitTheirContent(t *testing.T) {
	str := func(s string) string { return s }
	tb := widget.NewTable(
		widget.Column[string]{Title: i18n.RawText("Name"), Size: layout.Fit(), Value: str},
		widget.CountColumn(i18n.RawText("Len"), func(s string) int { return len(s) }),
		widget.Column[string]{Title: i18n.RawText("Note"), Value: func(s string) string { return strings.Repeat("x", len(s)*3) }},
	)
	tb.SetItems([]string{"a", "abcdef"})
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 30, Height: 3})
	// Name fits "abcdef", Len its title and arrow room, Note grows into the rest
	wantRows(t, h, "roomy", " Name   Len   Note", " a      1     xxx", " abcdef 6     xxxxxxxxxxxxxx…")
	if got := tb.NaturalWidth(theme.NewStyles(theme.Default.Palette(true))); got != 2+6+1+5+1+18 {
		t.Fatalf("natural: %d", got)
	}
	h.Click(8, 0)
	if col, _ := tb.Sorted(); col != 1 {
		t.Fatalf("header click sorted %d", col)
	}

	h.Send(tea.WindowSizeMsg{Width: 20, Height: 3})
	// rigid columns keep their width, Note shrinks
	wantRows(t, h, "narrow", " Name   Len ▲ Note", " a      1     xxx", " abcdef 6     xxxx…")

	tb.SetItems([]string{"abcdefghij"})
	// Name is rigid; Len and Note shrink and share the rest
	wantRows(t, h, "refit after SetItems", " Name       … ▲ No…", " abcdefghij 10  xx…")
}

func TestTableShowKeepsColumnWidths(t *testing.T) {
	str := func(s string) string { return s }
	tb := widget.NewTable(
		widget.Column[string]{Title: i18n.RawText("Name"), Size: layout.Fit(), Value: str},
		widget.Column[string]{Title: i18n.RawText("Note"), Size: layout.Fit(), Value: strings.ToUpper},
	)
	st := theme.NewStyles(theme.Default.Palette(true))
	tb.SetItems([]string{"a", "abcdef"})
	natural := tb.NaturalWidth(st)
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 30, Height: 3})
	tb.Show([]string{"a"})
	// widths stay those of all items, a search does not reflow them
	wantRows(t, h, "shown", " Name   Note", " a      A")
	if got := tb.NaturalWidth(st); got != natural {
		t.Fatalf("natural after Show: %d, want %d", got, natural)
	}
	tb.SetItems([]string{"a"})
	wantRows(t, h, "set", " Name Note", " a    A")
}
