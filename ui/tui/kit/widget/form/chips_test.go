// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type tagged struct {
	Name   string   `form:"name"`
	Labels []string `form:"labels"`
	Hosts  []int    `form:"hosts"`
}

func tagForm(next *int, submitted *tagged, changes *int) *form.Form[tagged] {
	return form.New[tagged](
		form.NewText("name", i18n.RawText("Name")),
		form.NewTags("labels", i18n.RawText("Labels")).Placeholder(i18n.RawText("add label")),
		form.NewChips("hosts", i18n.RawText("Hosts"),
			func(id int) string { return fmt.Sprintf("host-%d", id) },
			func(c *kit.Ctx, current []int, add func(int) tea.Cmd) tea.Cmd { return add(*next) },
		).Edit(func(c *kit.Ctx, v int, set func(int) tea.Cmd) tea.Cmd { return set(v * 10) }),
		form.NewButton(i18n.RawText("Save"), form.Do(form.Submit), keys.Save()),
	).
		OnSubmit(func(c *kit.Ctx, d tagged, err error) tea.Cmd { *submitted = d; return nil }).
		OnChange(func(*kit.Ctx) tea.Cmd { *changes++; return nil })
}

func TestTagsEnterAddsAndBackspaceRemoves(t *testing.T) {
	var got tagged
	next, changes := 1, 0
	h := kittest.New(t, tagForm(&next, &got, &changes))
	h.Press("tab")
	h.Type("web")
	h.Press("enter")
	h.Type(" db ")
	h.Press("enter")
	h.Type("web")
	h.Press("enter")
	if s := ansi.Strip(h.View()); !strings.Contains(s, " web   db ") {
		t.Fatalf("chips not shown:\n%s", s)
	}
	h.Press("backspace") // into the chips
	h.Press("backspace") // removes db
	h.Type("x")          // back to the input
	h.Press("enter")
	h.Press("ctrl+s")
	if !slices.Equal(got.Labels, []string{"web", "x"}) {
		t.Fatalf("labels = %q", got.Labels)
	}
	if changes == 0 {
		t.Fatalf("OnChange did not fire")
	}
}

func TestTagsEmptyEnterMovesOn(t *testing.T) {
	var got tagged
	next, changes := 7, 0
	h := kittest.New(t, tagForm(&next, &got, &changes))
	h.Press("tab")
	h.Press("enter") // empty: on to hosts
	h.Press("enter") // [+]
	h.Press("ctrl+s")
	if len(got.Labels) != 0 || !slices.Equal(got.Hosts, []int{7}) {
		t.Fatalf("got %+v", got)
	}
}

func TestChipsAddEditRemove(t *testing.T) {
	var got tagged
	next, changes := 1, 0
	f := tagForm(&next, &got, &changes)
	f.FocusID("hosts")
	h := kittest.New(t, f)
	h.Press("enter")
	next = 2
	h.Press("enter")
	h.Press("enter") // duplicate is ignored
	if s := ansi.Strip(h.View()); !strings.Contains(s, " host-1   host-2  [+]") {
		t.Fatalf("chips:\n%s", s)
	}
	h.Press("left") // host-2
	h.Press("left") // host-1
	h.Press("enter")
	h.Press("right") // host-2
	h.Press("delete")
	h.Press("ctrl+s")
	if !slices.Equal(got.Hosts, []int{10}) {
		t.Fatalf("hosts = %v", got.Hosts)
	}
}

func TestChipsMouse(t *testing.T) {
	var got tagged
	next, changes := 3, 0
	f := tagForm(&next, &got, &changes)
	f.SetInitial(tagged{Hosts: []int{1, 2}})
	h := kittest.New(t, f)
	clickText := func(s string) {
		t.Helper()
		for y, l := range strings.Split(ansi.Strip(h.View()), "\n") {
			if before, _, ok := strings.Cut(l, s); ok {
				h.Click(ansi.StringWidth(before), y)
				return
			}
		}
		t.Fatalf("%q not on screen", s)
	}
	clickText("[+]")
	clickText("host-1")
	clickText("×")
	if !f.Changed() {
		t.Fatalf("form should be changed")
	}
	h.Press("ctrl+s")
	if !slices.Equal(got.Hosts, []int{2, 3}) {
		t.Fatalf("hosts = %v", got.Hosts)
	}
}

func TestTagsStayOnTheirLineWhenHighlighted(t *testing.T) {
	var got tagged
	next, changes := 1, 0
	f := tagForm(&next, &got, &changes)
	f.SetInitial(tagged{Labels: []string{"web", "db"}})
	h := kittest.New(t, f)
	h.Send(tea.WindowSizeMsg{Width: 28, Height: 12})
	line := func() string {
		t.Helper()
		for l := range strings.SplitSeq(ansi.Strip(h.View()), "\n") {
			if strings.Contains(l, "web") {
				return l
			}
		}
		t.Fatalf("no tags line:\n%s", ansi.Strip(h.View()))
		return ""
	}
	if l := line(); !strings.HasPrefix(l, ">  web   db  add label") {
		t.Fatalf("prompt first, then chips and input: %q", l)
	}
	h.Press("tab")
	h.Press("backspace")
	if l := line(); !strings.HasPrefix(l, ">  web   db ×  add label") {
		t.Fatalf("a highlighted chip must not push the input to the next line: %q", l)
	}
}

func TestChipsEnterRemovesWithoutEdit(t *testing.T) {
	e := form.NewChips("ids", nil, func(id int) string { return fmt.Sprint(id) }, nil)
	f := form.New[map[string]any](e)
	f.SetInitial(map[string]any{"ids": []int{1, 2, 3}})
	// without Add the element only takes focus once it has values
	f.FocusFirst()
	h := kittest.New(t, f)
	h.Press("right")
	h.Press("enter")
	h.Press("enter")
	if !slices.Equal(e.Items(), []int{1}) {
		t.Fatalf("enter should remove: %v", e.Items())
	}
}

func TestTagsEnterOnChipRemoves(t *testing.T) {
	var got tagged
	next, changes := 1, 0
	f := tagForm(&next, &got, &changes)
	f.SetInitial(tagged{Labels: []string{"web", "db"}})
	h := kittest.New(t, f)
	h.Press("tab")
	h.Press("backspace") // highlights db
	h.Press("enter")
	h.Press("enter") // web
	h.Press("ctrl+s")
	if len(got.Labels) != 0 {
		t.Fatalf("enter on a chip should remove it: %q", got.Labels)
	}
}

func TestTagsNormalizedStaySorted(t *testing.T) {
	var got tagged
	f := form.New[tagged](
		form.NewTags("labels", i18n.RawText("Labels")).Normalize(func(s string) (string, error) { return strings.ToLower(s), nil }),
		form.NewButton(i18n.RawText("Save"), form.Do(form.Submit), keys.Save()),
	).SetInitial(tagged{Labels: []string{"a", "b"}}).
		OnSubmit(func(c *kit.Ctx, d tagged, err error) tea.Cmd { got = d; return nil })
	h := kittest.New(t, f)
	h.Press("left") // into the chips, on b
	h.Press("left") // a
	h.Press("backspace")
	h.Type("A")
	h.Press("enter")
	if f.Changed() {
		t.Errorf("removing and re-adding a tag changed the form")
	}
	h.Press("ctrl+s")
	if !slices.Equal(got.Labels, []string{"a", "b"}) {
		t.Fatalf("labels = %q", got.Labels)
	}
}
