// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type prefs struct {
	Size  string   `form:"size"`
	Level int      `form:"level"`
	Days  []string `form:"days"`
}

func newPrefs() *form.Form[prefs] {
	return form.New[prefs](
		form.NewHeading(i18n.RawText("Prefs")),
		form.NewRadio("size", i18n.RawText("Size"), []string{"S", "M", "L"}, nil).Required(),
		form.NewSeparator(),
		form.NewChoice("level", i18n.RawText("Level"), []int{1, 2, 3}, nil).Placeholder(i18n.RawText("pick")),
		form.NewCheckGroup("days", i18n.RawText("Days"), []string{"mo", "tu", "we"}, nil).Vertical(),
	)
}

func TestRadioSelectCheckGroupKeys(t *testing.T) {
	f := newPrefs()
	h := kittest.New(t, f)
	if f.Validate() {
		t.Fatalf("required radio without selection must fail")
	}
	h.Press("right") // selects S
	h.Press("right") // M
	h.Press("down")  // to the select
	h.Press("left")  // wraps to 3
	h.Press("down")  // to the days
	h.Press("space") // mo
	h.Press("down")
	h.Press("down")
	h.Press("enter") // we
	got, _ := f.Get()
	if got.Size != "M" || got.Level != 3 || !slices.Equal(got.Days, []string{"mo", "we"}) {
		t.Fatalf("got %+v", got)
	}
	h.Press("down") // past the last day: wraps to the radio
	h.Press("right")
	h.Press("right") // at L the radio leaves to the select
	if got, _ := f.Get(); got.Size != "L" || got.Level != 3 {
		t.Fatalf("got %+v", got)
	}
}

func TestOptionsRenderAndClick(t *testing.T) {
	f := newPrefs()
	f.SetInitial(prefs{Size: "L", Days: []string{"tu"}})
	h := kittest.New(t, f)
	s := ansi.Strip(h.View())
	for _, want := range []string{"Prefs", "Size *", "( ) S  ( ) M  (•) L", "───", "◂ pick ▸", "[ ] mo", "[x] tu"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
	lines := strings.Split(s, "\n")
	y := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "( ) M") })
	h.Click(strings.Index(lines[y], "( ) M"), y)
	y = slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "[ ] mo") })
	h.Click(1, y)
	if got, _ := f.Get(); got.Size != "M" || !slices.Equal(got.Days, []string{"mo", "tu"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestSelectPopup(t *testing.T) {
	changes := 0
	f := form.New[prefs](
		form.NewSelect("level", i18n.RawText("Level"), []int{1, 2, 3}, nil),
	).OnChange(func(*kit.Ctx) tea.Cmd { changes++; return nil })
	f.SetInitial(prefs{Level: 1})
	h := kittest.New(t, f)
	h.Press("enter")
	if s := ansi.Strip(h.View()); strings.Count(s, "Level") < 2 {
		t.Fatalf("enter should open the popup:\n%s", s)
	}
	h.Press("down")
	h.Press("enter")
	if got, _ := f.Get(); got.Level != 2 || changes != 1 {
		t.Fatalf("got %+v after %d changes", got, changes)
	}
	h.Press("enter")
	h.Press("down")
	h.Press("esc")
	if got, _ := f.Get(); got.Level != 2 || changes != 1 {
		t.Fatalf("esc must keep the value: %+v after %d changes", got, changes)
	}
}

func TestSelectMouseAndSideKeys(t *testing.T) {
	f := form.New[prefs](
		form.NewSelect("level", i18n.RawText("Level"), []int{1, 2, 3}, nil),
	)
	f.SetInitial(prefs{Level: 1})
	h := kittest.New(t, f)
	h.Press("left")
	h.Press("right")
	if got, _ := f.Get(); got.Level != 1 {
		t.Fatalf("←/→ must not change a select: %+v", got)
	}
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	y := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "[ 1 ]") })
	if y < 0 {
		t.Fatalf("no [ 1 ] in:\n%s", strings.Join(lines, "\n"))
	}
	h.Click(ansi.StringWidth(lines[y][:strings.Index(lines[y], "[")]), y)
	h.Press("down")
	h.Press("enter")
	if got, _ := f.Get(); got.Level != 2 {
		t.Fatalf("a click should open the popup: %+v", got)
	}
}

// Side by side options that do not fit wrap, and clicks find them there.
func TestRadioWraps(t *testing.T) {
	type pick struct {
		Action string `form:"action"`
	}
	f := form.New[pick](form.NewRadio("action", i18n.RawText("Action"), []string{"back up", "restore", "migrate"}, nil))
	h := kittest.New(t, f)
	h.Send(tea.WindowSizeMsg{Width: 24, Height: 10})
	h.Settle()
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	if !strings.Contains(lines[1], "back up") || !strings.Contains(lines[2], "( ) migrate") {
		t.Fatalf("options should wrap:\n%s", strings.Join(lines, "\n"))
	}
	h.Click(2, 2)
	if got, _ := f.Get(); got.Action != "migrate" {
		t.Fatalf("click on the second line picked %q", got.Action)
	}
}
