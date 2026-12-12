// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget_test

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

type keyed struct {
	bindings []kit.Binding
}

func (k *keyed) Render(c *kit.Ctx, w, h int) string { return "body" }
func (k *keyed) Bindings(c *kit.Ctx) []kit.Binding  { return k.bindings }

func TestKeyHelpShowsAndRunsBindings(t *testing.T) {
	fired := ""
	body := &keyed{bindings: []kit.Binding{
		{Key: key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "alpha")), Do: func(*kit.Ctx) tea.Cmd { fired = "a"; return nil }},
		{Key: key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "beta")), Do: func(*kit.Ctx) tea.Cmd { fired = "b"; return nil }},
	}}
	help := widget.NewKeyHelp()
	root := layout.NewStack(layout.Vertical,
		layout.Item{Comp: body, Size: layout.Flex(1)},
		layout.Item{Comp: help, Size: layout.Fixed(1)},
	)
	h := kittest.New(t, root)
	view := ansi.Strip(h.View())
	last := strings.Split(view, "\n")[23]
	if !strings.HasPrefix(last, "a alpha • b beta") {
		t.Fatalf("help line: %q", last)
	}
	h.Click(strings.Index(last, "beta"), 23)
	if fired != "b" {
		t.Fatalf("click on help entry did not run it: %q", fired)
	}
	if root.Focus != 0 {
		t.Fatalf("clicking help must not steal focus from the body")
	}
}

func TestKeyHelpTruncates(t *testing.T) {
	var bs []kit.Binding
	for _, k := range []string{"a", "b", "c", "d", "e", "f"} {
		bs = append(bs, kit.Binding{Key: key.NewBinding(key.WithKeys(k), key.WithHelp(k, "something long")), Do: func(*kit.Ctx) tea.Cmd { return nil }})
	}
	root := layout.NewStack(layout.Horizontal,
		layout.Item{Comp: &keyed{bindings: bs}, Size: layout.Fixed(1)},
		layout.Item{Comp: widget.NewKeyHelp(), Size: layout.Fixed(40)},
	)
	h := kittest.New(t, root)
	line := ansi.Strip(strings.Split(h.View(), "\n")[0])
	if !strings.Contains(line, "…") || len([]rune(strings.TrimRight(line[1:], " "))) > 40 {
		t.Fatalf("not truncated: %q", line)
	}
}

func TestButtonsKeysAndClick(t *testing.T) {
	pressed := ""
	b := widget.NewButtons(
		widget.Button{Label: i18n.RawText("Ok"), Press: func(*kit.Ctx) tea.Cmd { pressed = "ok"; return nil }},
		widget.Button{Label: i18n.RawText("Cancel"), Keys: []key.Binding{key.NewBinding(key.WithKeys("esc"))}, Press: func(*kit.Ctx) tea.Cmd { pressed = "cancel"; return nil }},
	)
	h := kittest.New(t, b)
	h.Press("enter")
	if pressed != "ok" {
		t.Fatalf("enter: %q", pressed)
	}
	h.Press("esc")
	if pressed != "cancel" || b.Focus != 1 {
		t.Fatalf("esc: %q focus=%d", pressed, b.Focus)
	}
	line := ansi.Strip(strings.Split(h.View(), "\n")[0])
	h.Click(strings.Index(line, "Ok"), 0)
	if pressed != "ok" {
		t.Fatalf("click: %q", pressed)
	}
}

func TestListKeysWheelAndClick(t *testing.T) {
	var picked string
	l := widget.NewList([]string{"one", "two", "three"}, func(s string) string { return s },
		func(c *kit.Ctx, s string) tea.Cmd { picked = s; return nil })
	h := kittest.New(t, l)
	h.Press("down")
	h.Press("enter")
	if picked != "two" {
		t.Fatalf("enter: %q", picked)
	}
	h.View()
	h.Wheel(1, 0, true)
	if l.Cursor != 2 {
		t.Fatalf("wheel: %d", l.Cursor)
	}
	h.Click(1, 0)
	if picked != "one" {
		t.Fatalf("click: %q", picked)
	}
}

func TestTableScrollsAndClickSelects(t *testing.T) {
	tb := widget.NewTable(
		widget.Column[int]{Title: i18n.RawText("N"), Width: 3, Value: func(i int) string { return fmt.Sprint(i) }},
		widget.Column[int]{Title: i18n.RawText("Square"), Value: func(i int) string { return fmt.Sprint(i * i) }},
	)
	tb.SetRows([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 20, Height: 4})
	h.Press("G")
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	if !strings.HasPrefix(lines[0], "N   Square") || !strings.HasPrefix(lines[3], "9   81") {
		t.Fatalf("table:\n%s", strings.Join(lines, "\n"))
	}
	h.Click(0, 1)
	if r, _ := tb.Selected(); r != 7 {
		t.Fatalf("click selected %d", r)
	}
}

func newMulti(picked *[]string) *widget.MultiList[string] {
	return widget.NewMultiList([]string{"a", "b", "c", "d", "e", "f"}, func(s string) string { return s },
		func(c *kit.Ctx, items []string) tea.Cmd { *picked = items; return nil })
}

func wantSel(t *testing.T, l *widget.MultiList[string], step string, want ...int) {
	t.Helper()
	if got := l.SelectedIndexes(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%s: selected %v, want %v", step, got, want)
	}
}

func TestMultiListKeys(t *testing.T) {
	var picked []string
	l := newMulti(&picked)
	h := kittest.New(t, l)
	h.Press("down")
	wantSel(t, l, "down", 1)
	h.Press("ctrl+down")
	h.Press("ctrl+down")
	wantSel(t, l, "ctrl+down", 1)
	h.Press("space")
	wantSel(t, l, "space", 1, 3)
	h.Press("ctrl+down")
	h.Press("ctrl+down")
	h.Press("ctrl+shift+enter")
	wantSel(t, l, "ctrl+shift+enter", 1, 3, 4, 5)
	h.Press("shift+up")
	wantSel(t, l, "shift+up", 3, 4)
	h.Press("shift+up")
	wantSel(t, l, "shift+up to anchor", 3)
	h.Press("shift+up")
	wantSel(t, l, "shift+up again", 2, 3)
	h.Press("shift+end")
	wantSel(t, l, "shift+end", 3, 4, 5)
	h.Press("ctrl+a")
	wantSel(t, l, "ctrl+a", 0, 1, 2, 3, 4, 5)
	h.Press("enter")
	if len(picked) != 6 {
		t.Fatalf("enter: %v", picked)
	}
	h.Press("home")
	wantSel(t, l, "home", 0)
	h.Press("enter")
	if fmt.Sprint(picked) != "[a]" {
		t.Fatalf("enter: %v", picked)
	}
}

// Keys at the cursor act like a click with the same modifiers there; space
// is ctrl+enter.
func TestMultiListKeysAtCursorMatchClicks(t *testing.T) {
	var picked []string
	l := newMulti(&picked)
	h := kittest.New(t, l)
	h.Press("down")
	h.Press("ctrl+down")
	h.Press("ctrl+down")
	h.Press("shift+enter")
	wantSel(t, l, "shift+enter", 1, 2, 3)
	h.Press("ctrl+enter")
	wantSel(t, l, "ctrl+enter", 1, 2)
	h.Press("ctrl+down")
	h.Press("ctrl+down")
	h.Press("shift+space")
	wantSel(t, l, "shift+space", 1, 2, 3, 4, 5)
	h.Press("ctrl+up")
	h.Press("ctrl+shift+enter")
	wantSel(t, l, "ctrl+shift+enter shrinks the added range", 1, 2, 3, 4)
	h.Press("ctrl+shift+down")
	wantSel(t, l, "ctrl+shift+down", 1, 2, 3, 4, 5)
	h.Press("space")
	wantSel(t, l, "space", 1, 2, 3, 4)
	if picked != nil {
		t.Fatalf("keys at the cursor submitted: %v", picked)
	}
}

func TestMultiListMouse(t *testing.T) {
	var picked []string
	l := newMulti(&picked)
	h := kittest.New(t, l)
	h.View()
	click := func(y int, mod tea.KeyMod) {
		h.Send(tea.MouseClickMsg{X: 1, Y: y, Button: tea.MouseLeft, Mod: mod})
		h.Send(tea.MouseReleaseMsg{X: 1, Y: y, Button: tea.MouseLeft})
	}
	click(1, 0)
	wantSel(t, l, "click", 1)
	click(3, tea.ModCtrl)
	wantSel(t, l, "ctrl+click", 1, 3)
	click(5, tea.ModShift)
	wantSel(t, l, "shift+click", 3, 4, 5)
	click(0, tea.ModCtrl|tea.ModShift)
	wantSel(t, l, "ctrl+shift+click", 0, 1, 2, 3)
	click(3, tea.ModCtrl)
	click(3, tea.ModCtrl)
	if picked != nil {
		t.Fatalf("ctrl double click selected %v", picked)
	}

	h.Send(tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft})
	h.Send(tea.MouseMotionMsg{X: 1, Y: 4, Button: tea.MouseLeft})
	h.Send(tea.MouseReleaseMsg{X: 1, Y: 4, Button: tea.MouseLeft})
	wantSel(t, l, "drag", 1, 2, 3, 4)
	h.Send(tea.MouseMotionMsg{X: 1, Y: 5, Button: tea.MouseLeft})
	wantSel(t, l, "motion after release", 1, 2, 3, 4)
	h.Send(tea.MouseClickMsg{X: 1, Y: 0, Button: tea.MouseLeft, Mod: tea.ModCtrl})
	h.Send(tea.MouseMotionMsg{X: 1, Y: 2, Button: tea.MouseLeft})
	wantSel(t, l, "ctrl+drag", 0, 1, 2, 3, 4)

	click(2, 0)
	click(2, 0)
	if fmt.Sprint(picked) != "[c]" {
		t.Fatalf("double click: %v", picked)
	}
	picked = nil
	click(2, 0)
	if picked != nil {
		t.Fatalf("third click counted as double click: %v", picked)
	}
}

func TestMultiListHelp(t *testing.T) {
	var picked []string
	h := kittest.New(t, newMulti(&picked))
	var help []string
	for _, g := range h.App.Help() {
		for _, b := range g.Bindings {
			help = append(help, b.Key.Help().Key)
		}
	}
	got := strings.Join(help, " ")
	for _, want := range []string{"shift+↑/↓", "ctrl+shift+enter", "space", "ctrl+a", "enter"} {
		if !strings.Contains(got, want) {
			t.Fatalf("help %q misses %q", got, want)
		}
	}
}

func TestDisabledButtonIsSkipped(t *testing.T) {
	pressed := ""
	press := func(s string) func(*kit.Ctx) tea.Cmd {
		return func(*kit.Ctx) tea.Cmd { pressed = s; return nil }
	}
	b := widget.NewButtons(
		widget.Button{Label: i18n.RawText("A"), Press: press("a")},
		widget.Button{Label: i18n.RawText("B"), Keys: []key.Binding{key.NewBinding(key.WithKeys("b"))}, Disabled: true, Press: press("b")},
		widget.Button{Label: i18n.RawText("C"), Press: press("c")},
	)
	h := kittest.New(t, b)
	h.Press("right")
	if b.Focus != 2 {
		t.Fatalf("right did not skip the disabled button: %d", b.Focus)
	}
	h.Press("b")
	line := ansi.Strip(strings.Split(h.View(), "\n")[0])
	h.Click(strings.Index(line, "B"), 0)
	if pressed != "" {
		t.Fatalf("disabled button pressed")
	}
}

func TestDisabledWidgetsIgnoreInput(t *testing.T) {
	var picked string
	l := widget.NewList([]string{"one", "two", "three"}, func(s string) string { return s },
		func(c *kit.Ctx, s string) tea.Cmd { picked = s; return nil })
	l.Disabled = true
	h := kittest.New(t, l)
	h.Press("down")
	h.Press("enter")
	h.View()
	h.Wheel(1, 0, true)
	h.Click(1, 1)
	if picked != "" || l.Cursor != 0 {
		t.Fatalf("disabled list took input: picked=%q cursor=%d", picked, l.Cursor)
	}

	tb := widget.NewTable(widget.Column[string]{Title: i18n.RawText("Name"), Value: func(s string) string { return s }})
	tb.SetRows([]string{"a", "b"})
	tb.Disabled = true
	h = kittest.New(t, tb)
	h.Press("down")
	h.View()
	h.Click(1, 2)
	if tb.Cursor != 0 {
		t.Fatalf("disabled table moved: %d", tb.Cursor)
	}
}
