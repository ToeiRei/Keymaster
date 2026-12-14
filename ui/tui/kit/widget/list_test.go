// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

func str(s string) string { return s }

func newList(items []string, picked *[]string) *widget.List[string] {
	return widget.NewList(items, str, func(c *kit.Ctx, items []string) tea.Cmd { *picked = items; return nil })
}

func wantChecked(t *testing.T, l *widget.List[string], step string, want ...string) {
	t.Helper()
	if got := l.Checked(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%s: checked %v, want %v", step, got, want)
	}
}

func wantPicked(t *testing.T, picked []string, step string, want ...string) {
	t.Helper()
	if fmt.Sprint(picked) != fmt.Sprint(want) {
		t.Fatalf("%s: activated %v, want %v", step, picked, want)
	}
}

func lines(h *kittest.Harness) []string { return strings.Split(ansi.Strip(h.View()), "\n") }

func helpKeys(h *kittest.Harness) string {
	var ks []string
	for _, g := range h.App.Help() {
		for _, b := range g.Bindings {
			ks = append(ks, b.Key.Help().Key)
		}
	}
	return strings.Join(ks, " ")
}

func TestListSingle(t *testing.T) {
	var picked []string
	l := newList([]string{"one", "two", "three"}, &picked)
	h := kittest.New(t, l)
	h.Press("down")
	h.Press("enter")
	wantPicked(t, picked, "enter", "two")
	h.View()
	h.Wheel(1, 0, true)
	if cur, _ := l.Current(); cur != "three" {
		t.Fatalf("wheel: %q", cur)
	}
	h.Click(1, 0)
	wantPicked(t, picked, "click", "one")
	if strings.Contains(lines(h)[0], "[") {
		t.Fatalf("single list shows checkboxes: %q", lines(h)[0])
	}
}

func TestListReadOnly(t *testing.T) {
	l := widget.NewList([]string{"one", "two"}, str, nil)
	h := kittest.New(t, l)
	h.Press("down")
	h.Press("enter")
	h.View()
	h.Click(1, 0)
	if cur, _ := l.Current(); cur != "one" {
		t.Fatalf("cursor: %q", cur)
	}
	if strings.Contains(helpKeys(h), "enter") {
		t.Fatalf("read-only list offers enter: %q", helpKeys(h))
	}
}

func TestListMultiKeys(t *testing.T) {
	var picked []string
	l := newList([]string{"a", "b", "c", "d", "e", "f"}, &picked).Multi(true)
	h := kittest.New(t, l)
	h.Press("space")
	wantChecked(t, l, "space", "a")
	h.Press("space")
	wantChecked(t, l, "space again")
	h.Press("ctrl+a")
	wantChecked(t, l, "ctrl+a", "a", "b", "c", "d", "e", "f")
	h.Press("ctrl+a")
	wantChecked(t, l, "ctrl+a again")
	h.Press("enter")
	wantPicked(t, picked, "enter without checks", "a")
	h.Press("down")
	h.Press("space")
	h.Press("down")
	h.Press("space")
	h.Press("enter")
	wantPicked(t, picked, "enter", "b", "c")
	for _, want := range []string{"space", "ctrl+a", "enter"} {
		if !strings.Contains(helpKeys(h), want) {
			t.Fatalf("help %q misses %q", helpKeys(h), want)
		}
	}
}

func TestListMultiMouse(t *testing.T) {
	var picked []string
	l := newList([]string{"a", "b", "c", "d", "e", "f"}, &picked).Multi(true)
	h := kittest.New(t, l)
	if got := lines(h)[0]; !strings.HasPrefix(got, "[ ] a") {
		t.Fatalf("row: %q", got)
	}
	press := func(x, y int) { h.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}) }
	release := func(x, y int) { h.Send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}) }
	motion := func(x, y int) { h.Send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft}) }

	press(1, 1)
	release(1, 1)
	wantChecked(t, l, "click on box", "b")
	press(5, 3)
	release(5, 3)
	wantPicked(t, picked, "click on title", "d")
	wantChecked(t, l, "click on title keeps checks", "b")

	for i := 2; i <= 4; i++ {
		l.SetChecked(i, true)
	}
	press(1, 1)
	motion(1, 3)
	wantChecked(t, l, "drag spreads the unchecking", "e")
	motion(1, 2)
	release(1, 2)
	wantChecked(t, l, "dragging back restores rows", "d", "e")
	press(1, 0)
	motion(1, 1)
	release(1, 1)
	wantChecked(t, l, "drag spreads the checking", "a", "b", "d", "e")

	picked = nil
	press(5, 5)
	motion(5, 0)
	release(5, 0)
	wantPicked(t, picked, "press on a title", "f")
	wantChecked(t, l, "drag from a title", "a", "b", "d", "e")
}

type member struct {
	name   string
	groups []string
}

func memberGroups(m member) []widget.GroupKey {
	var gks []widget.GroupKey
	for _, g := range m.groups {
		gks = append(gks, widget.GroupKey{Key: g})
	}
	return gks
}

func newGrouped(picked *[]string, ms ...member) *widget.List[member] {
	l := widget.NewList(ms, func(m member) string { return m.name }, func(c *kit.Ctx, items []member) tea.Cmd {
		*picked = nil
		for _, m := range items {
			*picked = append(*picked, m.name)
		}
		return nil
	}).Multi(true).Groups(memberGroups)
	return l
}

func names(ms []member) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.name)
	}
	return out
}

func wantRows(t *testing.T, h *kittest.Harness, step string, want ...string) {
	t.Helper()
	got := lines(h)[:len(want)]
	for i := range got {
		got[i] = strings.TrimRight(got[i], " ")
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("%s:\n%s\nwant:\n%s", step, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestListGroups(t *testing.T) {
	var picked []string
	l := newGrouped(&picked,
		member{"alice", []string{"ops"}},
		member{"bob", []string{"dev"}},
		member{"carol", []string{"ops"}},
		member{"dave", []string{"misc"}},
	)
	h := kittest.New(t, l)
	wantRows(t, h, "tree",
		"[ ] ▾ ops",
		"[ ] │ alice",
		"[ ] │ carol",
		"[ ] ▾ dev",
		"[ ] │ bob",
		"[ ] ▾ misc",
		"[ ] │ dave",
	)
	h.Press("space")
	h.Press("down")
	h.Press("space")
	wantRows(t, h, "partial", "[-] ▾ ops", "[ ] │ alice", "[x] │ carol")
	h.Press("enter")
	wantPicked(t, picked, "enter", "carol")
	l.ClearChecked()
	h.Press("up")
	h.Press("enter")
	wantPicked(t, picked, "enter on a group", "alice", "carol")
	h.Press("space")
	h.Press("left")
	wantRows(t, h, "collapsed", "[x] ▸ ops", "[ ] ▾ dev")
	h.Press("right")
	h.Press("down")
	h.Press("left")
	if _, ok := l.Current(); ok {
		t.Fatalf("left on an item did not go to its group")
	}
	h.Send(tea.MouseClickMsg{X: 4, Y: 0, Button: tea.MouseLeft})
	wantRows(t, h, "click on the marker", "[x] ▸ ops")
	if got := names(l.Checked()); fmt.Sprint(got) != "[alice carol]" {
		t.Fatalf("collapse changed checks: %v", got)
	}
	h.Send(tea.MouseClickMsg{X: 7, Y: 1, Button: tea.MouseLeft})
	wantPicked(t, picked, "click on a group title", "bob")
	if !strings.Contains(helpKeys(h), "←") {
		t.Fatalf("help misses collapse: %q", helpKeys(h))
	}
}

func TestListGroupsSingle(t *testing.T) {
	var picked []string
	l := newGrouped(&picked, member{"alice", []string{"ops"}}, member{"bob", []string{"dev"}})
	l.Multi(false)
	h := kittest.New(t, l)
	wantRows(t, h, "tree", " ▾ ops", " │ alice", " ▾ dev", " │ bob")
	h.Press("enter")
	wantRows(t, h, "enter on a group collapses", " ▸ ops", " ▾ dev")
	h.Send(tea.MouseClickMsg{X: 4, Y: 0, Button: tea.MouseLeft})
	h.Press("down")
	h.Press("enter")
	wantPicked(t, picked, "enter on an item", "alice")
}

func TestListGroupWithoutKeyPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("an item without a group did not panic")
		}
	}()
	var picked []string
	newGrouped(&picked, member{"alice", []string{"ops"}}, member{"bob", nil})
}

func TestListItemInSeveralGroups(t *testing.T) {
	var picked []string
	l := newGrouped(&picked, member{"x", []string{"A", "B"}}, member{"y", []string{"A"}})
	h := kittest.New(t, l)
	wantRows(t, h, "tree", "[ ] ▾ A", "[ ] │ x", "[ ] │ y", "[ ] ▾ B", "[ ] │ x")
	h.Press("down")
	h.Press("space")
	wantRows(t, h, "copies in sync", "[-] ▾ A", "[x] │ x", "[ ] │ y", "[x] ▾ B", "[x] │ x")
	h.Press("enter")
	wantPicked(t, picked, "activated once", "x")
	l.ClearChecked()
	h.Send(tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft})
	h.Send(tea.MouseMotionMsg{X: 1, Y: 4, Button: tea.MouseLeft})
	h.Send(tea.MouseReleaseMsg{X: 1, Y: 4, Button: tea.MouseLeft})
	if got := names(l.Checked()); fmt.Sprint(got) != "[x y]" {
		t.Fatalf("drag over both copies: %v", got)
	}
	l.ClearChecked()
	h.Send(tea.MouseClickMsg{X: 1, Y: 4, Button: tea.MouseLeft})
	h.Send(tea.MouseMotionMsg{X: 1, Y: 2, Button: tea.MouseLeft})
	h.Send(tea.MouseMotionMsg{X: 1, Y: 4, Button: tea.MouseLeft})
	h.Send(tea.MouseReleaseMsg{X: 1, Y: 4, Button: tea.MouseLeft})
	if got := names(l.Checked()); fmt.Sprint(got) != "[x]" {
		t.Fatalf("drag back keeps the start's copy: %v", got)
	}
}

func TestListGroupsUnder(t *testing.T) {
	// two levels: the part before ":", then the whole tag, only under its part
	tags := map[string][]string{"x": {"os:debian", "site:berlin"}, "y": {"os:debian"}}
	ms := []member{{"x", nil}, {"y", nil}}
	part := func(m member) []widget.GroupKey {
		var gks []widget.GroupKey
		for _, t := range tags[m.name] {
			p, _, _ := strings.Cut(t, ":")
			gks = append(gks, widget.GroupKey{Key: p})
		}
		return gks
	}
	whole := func(m member) []widget.GroupKey {
		var gks []widget.GroupKey
		for _, t := range tags[m.name] {
			p, _, _ := strings.Cut(t, ":")
			gks = append(gks, widget.GroupKey{Key: t, Under: p})
		}
		return gks
	}
	l := widget.NewList(ms, func(m member) string { return m.name }, nil).Groups(part, whole)
	h := kittest.New(t, l)
	wantRows(t, h, "tree",
		" ▾ os",
		" │ ▾ os:debian",
		" │ │ x",
		" │ │ y",
		" ▾ site",
		" │ ▾ site:berlin",
		" │ │ x",
	)
}

func TestListGroupWithoutPlacePanics(t *testing.T) {
	// a nested key whose parent the item is not in would hide the item
	ms := []member{{"x", nil}}
	top := func(member) []widget.GroupKey { return []widget.GroupKey{{Key: "os"}} }
	nested := func(member) []widget.GroupKey { return []widget.GroupKey{{Key: "site:berlin", Under: "site"}} }
	defer func() {
		if recover() == nil {
			t.Fatal("an item without a group must panic, not vanish")
		}
	}()
	widget.NewList(ms, func(m member) string { return m.name }, nil).Groups(top, nested)
}

func TestListCurrentItems(t *testing.T) {
	var picked []string
	l := newGrouped(&picked, member{"x", []string{"A", "B"}}, member{"y", []string{"A"}})
	if got := names(l.CurrentItems()); fmt.Sprint(got) != "[x y]" {
		t.Fatalf("group row: %v", got)
	}
	l.SetCursor(1)
	if got := names(l.CurrentItems()); fmt.Sprint(got) != "[y]" {
		t.Fatalf("item row: %v", got)
	}
	if got := widget.NewList(nil, str, nil).CurrentItems(); got != nil {
		t.Fatalf("empty list: %v", got)
	}
}

func TestListIDKeepsChecksAndCursor(t *testing.T) {
	var picked []string
	l := newList([]string{"a", "b", "c"}, &picked).Multi(true).ID(str)
	l.SetChecked(0, true)
	l.SetChecked(1, true)
	l.SetCursor(0)
	l.SetItems([]string{"b", "c", "a"})
	wantChecked(t, l, "after SetItems", "b", "a")
	if cur, _ := l.Current(); cur != "a" {
		t.Fatalf("cursor: %q", cur)
	}
}

func TestListManyItems(t *testing.T) {
	items := make([]string, 10000)
	for i := range items {
		items[i] = fmt.Sprint(i)
	}
	l := widget.NewList(items, str, nil).Multi(true)
	h := kittest.New(t, l)
	h.Press("G")
	ls := lines(h)
	if len(ls) != 24 || !strings.HasPrefix(ls[23], "[ ] 9999") {
		t.Fatalf("window: %d lines, last %q", len(ls), ls[len(ls)-1])
	}
}

func TestDisabledListIgnoresInput(t *testing.T) {
	var picked []string
	l := newList([]string{"one", "two", "three"}, &picked)
	l.Disabled = true
	h := kittest.New(t, l)
	h.Press("down")
	h.Press("enter")
	h.View()
	h.Wheel(1, 0, true)
	h.Click(1, 1)
	if cur, _ := l.Current(); picked != nil || cur != "one" {
		t.Fatalf("disabled list took input: picked=%v cursor=%q", picked, cur)
	}
}

func TestListScrollModes(t *testing.T) {
	items := make([]string, 20)
	for i := range items {
		items[i] = fmt.Sprintf("item%02d", i)
	}
	for _, tc := range []struct {
		name   string
		scroll widget.Scroll
		first  string
	}{
		{"edge", widget.ScrollEdge(), "item02"},
		{"margin", widget.ScrollMargin(1), "item03"},
		{"center", widget.ScrollCenter(), "item04"},
		{"paged", widget.ScrollPaged(), "item05"},
	} {
		l := widget.NewList(items, str, nil).Scroll(tc.scroll)
		h := kittest.New(t, l)
		h.Send(tea.WindowSizeMsg{Width: 40, Height: 5})
		for range 6 {
			h.Press("down")
		}
		if first := strings.Fields(ansi.Strip(h.View()))[0]; first != tc.first {
			t.Errorf("%s: first visible row %s, want %s", tc.name, first, tc.first)
		}
	}
}

func TestListScrollCenterStopsAtTheEnd(t *testing.T) {
	items := make([]string, 20)
	for i := range items {
		items[i] = fmt.Sprintf("item%02d", i)
	}
	h := kittest.New(t, widget.NewList(items, str, nil).Scroll(widget.ScrollCenter()))
	h.Send(tea.WindowSizeMsg{Width: 40, Height: 5})
	h.Press("end")
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	if first, last := strings.TrimSpace(lines[0]), strings.TrimSpace(lines[len(lines)-1]); first != "item15" || last != "item19" {
		t.Fatalf("view %q … %q, want item15 … item19", first, last)
	}
}
