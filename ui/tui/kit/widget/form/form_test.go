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
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

type account struct {
	Username string `form:"username"`
	Port     string `form:"port"`
	Active   bool   `form:"active"`
	Group    string `form:"group"`
}

type result struct {
	data   account
	err    error
	called int
}

func newForm(r *result) *form.Form[account] {
	return form.New[account](
		form.NewText("username", i18n.RawText("User")).Placeholder(i18n.RawText("name")),
		form.NewText("port", i18n.RawText("Port")),
		form.NewCheckbox("active", i18n.RawText("Active")),
		form.NewPicker("group", i18n.RawText("Group"), func(c *kit.Ctx, current string, set func(string) tea.Cmd) tea.Cmd {
			return set(current + "+")
		}, func(s string) string { return s }),
		form.Row(
			form.NewButton(i18n.RawText("Cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.RawText("Save"), form.Do(form.Submit), keys.Save()),
		),
	).OnSubmit(func(c *kit.Ctx, data account, err error) tea.Cmd {
		r.data, r.err = data, err
		r.called++
		return nil
	})
}

func TestTypeNavigateSubmit(t *testing.T) {
	var r result
	f := newForm(&r)
	f.SetInitial(account{"root", "22", false, "g"})
	h := kittest.New(t, f)
	h.Press("end")
	h.Type("?x")
	h.Press("tab")
	h.Press("backspace")
	h.Type("3")
	h.Press("enter") // next: checkbox
	h.Press("space")
	h.Press("down") // picker
	h.Press("enter")
	h.Press("ctrl+s")
	if r.called != 1 || r.err != nil {
		t.Fatalf("submit: called=%d err=%v", r.called, r.err)
	}
	if want := (account{"root?x", "23", true, "g+"}); r.data != want {
		t.Fatalf("data = %+v, want %+v", r.data, want)
	}
}

func TestKeysBubbleOutOfTextFields(t *testing.T) {
	var r result
	f := newForm(&r)
	h := kittest.New(t, f, kit.WithFallback(func(c *kit.Ctx) []kit.Binding {
		return []kit.Binding{{Key: keys.Help(), Do: func(*kit.Ctx) tea.Cmd { t.Error("? reached the fallback"); return nil }}}
	}))
	h.Type("a?b")
	h.Press("ctrl+s")
	if r.called != 1 || r.data.Username != "a?b" {
		t.Fatalf("called=%d data=%+v", r.called, r.data)
	}
}

func TestDiscardGuard(t *testing.T) {
	var r result
	cancelled, guarded := 0, 0
	var discard func() tea.Cmd
	f := newForm(&r).
		OnCancel(func(c *kit.Ctx) tea.Cmd { cancelled++; return nil }).
		DiscardGuard(func(c *kit.Ctx, d func() tea.Cmd) tea.Cmd { guarded++; discard = d; return nil })
	f.SetInitial(account{"root", "22", false, ""})
	h := kittest.New(t, f)

	h.Press("esc")
	if cancelled != 1 || guarded != 0 {
		t.Fatalf("unchanged form: cancelled=%d guarded=%d", cancelled, guarded)
	}
	h.Type("x")
	h.Press("esc")
	if cancelled != 1 || guarded != 1 {
		t.Fatalf("changed form: cancelled=%d guarded=%d", cancelled, guarded)
	}
	discard()
	if cancelled != 2 {
		t.Fatalf("discard did not cancel")
	}
}

func TestResetRestoresInitialData(t *testing.T) {
	var r result
	f := newForm(&r)
	f.SetInitial(account{"root", "22", true, "g"})
	h := kittest.New(t, f)
	h.Type("xyz")
	h.Press("tab")
	if !f.Changed() {
		t.Fatalf("form should be changed")
	}
	f.Reset(nil)
	if d, _ := f.Get(); f.Changed() {
		t.Fatalf("reset kept changes: %+v", d)
	}
	if f.FocusedChild() != f.Elem("username") {
		t.Fatalf("reset should focus the first element")
	}
}

func TestClickFocusesAndPresses(t *testing.T) {
	var r result
	f := newForm(&r)
	h := kittest.New(t, f)
	x, y := find(t, h.View(), "[ ] Active")
	h.Click(x, y)
	if f.FocusedChild() != f.Elem("active") || f.Elem("active").Value() != true {
		t.Fatalf("click on checkbox: focused=%v value=%v", f.FocusedChild() == f.Elem("active"), f.Elem("active").Value())
	}
	x, y = find(t, h.View(), "Save")
	h.Click(x, y)
	if r.called != 1 {
		t.Fatalf("click on save did not submit")
	}
}

func TestScrollKeepsFocusVisible(t *testing.T) {
	var r result
	f := newForm(&r)
	h := kittest.New(t, f)
	h.Send(tea.WindowSizeMsg{Width: 40, Height: 3})
	for range 4 {
		h.Press("tab")
	}
	s := ansi.Strip(h.View())
	if !strings.Contains(s, "Cancel") || strings.Contains(s, "User") {
		t.Fatalf("buttons should be scrolled into view:\n%s", s)
	}
	h.Press("tab")
	h.Press("tab")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "User") {
		t.Fatalf("wrapping to the top should scroll back:\n%s", s)
	}
}

func TestCompactCentered(t *testing.T) {
	f := form.New[struct{}](
		form.NewLabel(i18n.RawText("Sure?")),
		form.Row(
			form.NewButton(i18n.RawText("No"), nil),
			form.NewButton(i18n.RawText("Yes"), nil),
		),
	).Compact().Align(form.Center)
	h := kittest.New(t, f)
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	if got := strings.TrimRight(lines[0], " "); got != "    Sure?" && got != "   Sure?" {
		t.Fatalf("label not centred over the buttons: %q / %q", lines[0], lines[1])
	}
	if !strings.HasPrefix(lines[1], "[ No ] [ Yes ]") {
		t.Fatalf("buttons: %q", lines[1])
	}
}

func TestOnChangeFiresOnInputOnly(t *testing.T) {
	var r result
	changes := 0
	f := newForm(&r).OnChange(func(*kit.Ctx) tea.Cmd { changes++; return nil })
	h := kittest.New(t, f)
	h.Type("ab")
	h.Press("left") // moves the cursor, value unchanged
	h.Press("tab")
	h.Press("tab")
	h.Press("space") // checkbox
	h.Press("tab")
	h.Press("enter") // picker
	if changes != 4 {
		t.Fatalf("changes = %d, want 4", changes)
	}
}

func TestOnEdgeAtTheEnds(t *testing.T) {
	var r result
	var edges []form.Action
	f := newForm(&r).OnEdge(func(c *kit.Ctx, a form.Action) tea.Cmd { edges = append(edges, a); return nil })
	h := kittest.New(t, f)
	h.Press("shift+tab")
	if len(edges) != 1 || edges[0] != form.Prev || f.FocusedChild() != f.Elem("username") {
		t.Fatalf("prev at the start: edges=%v", edges)
	}
	f.FocusLast()
	h.Press("tab")
	last := f.FocusedChild()
	if len(edges) != 2 || edges[1] != form.Next {
		t.Fatalf("next at the end: edges=%v", edges)
	}
	h.Press("shift+tab")
	if f.FocusedChild() == last {
		t.Fatalf("inside the form focus should still move")
	}
}

func TestOnEnterReplacesNext(t *testing.T) {
	entered := 0
	f := form.New[map[string]any](
		form.NewText("q", nil).OnEnter(func(*kit.Ctx) tea.Cmd { entered++; return nil }),
		form.NewText("other", nil),
	)
	h := kittest.New(t, f)
	h.Press("enter")
	if entered != 1 || f.FocusedChild() != f.Elem("q") {
		t.Fatalf("entered=%d", entered)
	}
}

func TestWrappingKeepsGroupsTogether(t *testing.T) {
	btn := func(s string) *form.Button { return form.NewButton(i18n.RawText(s), nil) }
	f := form.New[map[string]any](form.Row(btn("aaaa"), btn("bbbb")).Group(btn("cccc"), btn("dddd")).Left().Wrapping())
	h := kittest.New(t, f)
	for _, tc := range []struct {
		width int
		lines []string
	}{
		{40, []string{"[ aaaa ] [ bbbb ] [ cccc ] [ dddd ]"}},
		{30, []string{"[ aaaa ] [ bbbb ]", "[ cccc ] [ dddd ]"}},
		{12, []string{"[ aaaa ]", "[ bbbb ]", "[ cccc ]", "[ dddd ]"}},
	} {
		h.Send(tea.WindowSizeMsg{Width: tc.width, Height: 10})
		lines := strings.Split(ansi.Strip(h.View()), "\n")
		for i, want := range tc.lines {
			if strings.TrimRight(lines[i], " ") != want {
				t.Fatalf("width %d line %d = %q, want %q", tc.width, i, lines[i], want)
			}
		}
	}
}

// fill renders its letter across the width it gets.
type fill struct {
	r   string
	nat int
}

func (e *fill) Render(c *kit.Ctx, w, h int) string { return strings.Repeat(e.r, w) }
func (e *fill) Value() any                         { return nil }
func (e *fill) SetValue(any)                       {}
func (e *fill) Reset()                             {}
func (e *fill) Focusable() bool                    { return false }
func (e *fill) NaturalWidth() int                  { return e.nat }

func TestRowWidths(t *testing.T) {
	for _, tc := range []struct {
		align form.Align
		width int
		want  string
	}{
		{form.Stretch, 20, "aaa bbbbbbb cccccccc"},
		{form.Left, 20, "aa bbbbbb cccccc"},
		{form.Right, 20, "    aa bbbbbb cccccc"},
		// overflow: even shares; without Stretch a short field keeps its width
		{form.Stretch, 14, "aaaa bbbb cccc"},
		{form.Left, 14, "aa bbbbb ccccc"},
	} {
		f := form.New[map[string]any](form.Row(
			&fill{"a", 2},
			&fill{"h", 0},
			&fill{"b", 6},
			&fill{"c", 6},
		).Align(tc.align))
		h := kittest.New(t, f)
		h.Send(tea.WindowSizeMsg{Width: tc.width, Height: 1})
		if got := strings.TrimRight(ansi.Strip(h.View()), " "); got != tc.want {
			t.Errorf("align %d width %d: %q, want %q", tc.align, tc.width, got, tc.want)
		}
	}
}

func TestArrowsLeaveTextAtItsEdges(t *testing.T) {
	var r result
	f := newForm(&r)
	f.SetInitial(account{"ab", "22", false, ""})
	h := kittest.New(t, f)
	h.Press("left")  // inside the text: moves the cursor
	h.Press("right") // at the end again
	h.Press("right") // on to port
	h.Type("3")
	h.Press("home")
	h.Press("left") // back to username, cursor still at its end
	h.Type("c")
	h.Press("ctrl+s")
	if r.data.Username != "abc" || r.data.Port != "223" {
		t.Fatalf("data = %+v", r.data)
	}
}

func TestDisabledFormTakesNoInput(t *testing.T) {
	var r result
	f := newForm(&r)
	f.SetInitial(account{"root", "22", false, "g"})
	f.Disabled = true
	h := kittest.New(t, f)
	h.Type("x")
	h.Press("tab")
	h.Press("ctrl+s")
	x, y := find(t, h.View(), "[ ] Active")
	h.Click(x, y)
	if r.called != 0 || f.Changed() || f.FocusedChild() != f.Elem("username") {
		t.Fatalf("disabled form took input: called=%d changed=%v", r.called, f.Changed())
	}
	if len(h.App.Help()) != 0 {
		t.Fatalf("disabled form shows help: %+v", h.App.Help())
	}
	if data, _ := f.Get(); data.Username != "root" {
		t.Fatalf("disabled form lost its data: %+v", data)
	}

	f.Disabled = false
	h.Press("end")
	h.Type("x")
	if data, _ := f.Get(); data.Username != "rootx" {
		t.Fatalf("enabled form ignores typing: %+v", data)
	}
}

func TestDisabledElementIsSkipped(t *testing.T) {
	var r result
	f := newForm(&r)
	f.SetInitial(account{"root", "22", false, "g"})
	f.Elem("port").(*form.Text).Disabled = true
	h := kittest.New(t, f)
	h.Press("tab")
	if f.FocusedChild() != f.Elem("active") {
		t.Fatalf("tab did not skip the disabled field")
	}
	x, y := find(t, h.View(), "22")
	h.Click(x, y)
	if f.FocusedChild() != f.Elem("active") {
		t.Fatalf("click focused the disabled field")
	}

	f.FocusID("username")
	f.Elem("username").(*form.Text).Disabled = true
	h.Type("z")
	h.Press("tab")
	if f.FocusedChild() != f.Elem("active") {
		t.Fatalf("tab did not leave the disabled active field")
	}
	if data, _ := f.Get(); data.Username != "root" || data.Port != "22" {
		t.Fatalf("disabled fields changed or lost: %+v", data)
	}
}

func find(t *testing.T, view, s string) (int, int) {
	t.Helper()
	lines := strings.Split(ansi.Strip(view), "\n")
	for y, l := range lines {
		if before, _, ok := strings.Cut(l, s); ok {
			return ansi.StringWidth(before), y
		}
	}
	t.Fatalf("%q not on screen:\n%s", s, strings.Join(lines, "\n"))
	return 0, 0
}

func TestSpacerTakesItsHeight(t *testing.T) {
	f := form.New[struct{}](
		form.NewLabel(i18n.RawText("A")),
		form.NewSpacer(2),
		form.NewLabel(i18n.RawText("B")),
	)
	h := kittest.New(t, f)
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	if len(lines) < 4 || !strings.HasPrefix(lines[3], "B") {
		t.Fatalf("spacer should add two lines:\n%s", strings.Join(lines, "\n"))
	}
}

func TestFocusID(t *testing.T) {
	var r result
	f := newForm(&r)
	h := kittest.New(t, f)
	f.FocusID("group")
	h.Press("enter")
	if d, _ := f.Get(); d.Group != "+" {
		t.Fatalf("FocusID did not focus the picker: %+v", d)
	}
}

func TestPickerWithoutFormat(t *testing.T) {
	f := form.New[map[string]any](form.NewPicker[int]("n", i18n.RawText("N"), nil, nil))
	if err := f.Set(map[string]any{"n": 42}); err != nil {
		t.Fatal(err)
	}
	h := kittest.New(t, f)
	if s := ansi.Strip(h.View()); !strings.Contains(s, "[ 42 ]") {
		t.Fatalf("value not shown:\n%s", s)
	}
}

func TestNaturalWidthSkipsHidden(t *testing.T) {
	f := form.New[map[string]any](form.Row(
		form.NewText("a", nil).Width(10),
		form.NewHidden("h"),
		form.NewText("b", nil).Width(10),
	))
	if w := f.NaturalWidth(); w != 21 {
		t.Fatalf("natural width = %d, want 21 (no gap for the hidden element)", w)
	}
}

func TestFormScrollModes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scroll widget.Scroll
		first  string
	}{
		{"edge", widget.ScrollEdge(), "F3"},
		{"center", widget.ScrollCenter(), "F4"},
	} {
		var parts []form.Part
		for i := range 10 {
			parts = append(parts, form.NewText(fmt.Sprint("f", i), i18n.RawText(fmt.Sprint("F", i))))
		}
		h := kittest.New(t, form.New[map[string]any](parts...).Scroll(tc.scroll))
		h.Send(tea.WindowSizeMsg{Width: 40, Height: 6})
		for range 5 {
			h.Press("tab")
		}
		if first := strings.TrimSpace(strings.Split(ansi.Strip(h.View()), "\n")[0]); first != tc.first {
			t.Errorf("%s: first line %q, want %q", tc.name, first, tc.first)
		}
	}
}

func TestWheelMovesFocus(t *testing.T) {
	f := form.New[map[string]any](
		form.NewText("a", i18n.RawText("A")),
		form.NewNumber("n", i18n.RawText("N")),
		form.NewText("b", i18n.RawText("B")),
	)
	h := kittest.New(t, f)
	y := slices.IndexFunc(strings.Split(ansi.Strip(h.View()), "\n"), func(l string) bool { return strings.Contains(l, "N") })
	h.Wheel(1, y, false)
	if f.FocusedChild() != f.Elem("a") {
		t.Fatal("wheel up at the top must not wrap")
	}
	h.Wheel(1, y, true)
	if f.FocusedChild() != f.Elem("n") || f.Elem("n").Value() != 0 {
		t.Fatalf("wheel over the unfocused number should only focus it, value %v", f.Elem("n").Value())
	}
	h.Wheel(1, y, false)
	if f.Elem("n").Value() != 1 {
		t.Fatalf("wheel over the focused number should step it, got %v", f.Elem("n").Value())
	}
	h.Wheel(1, 0, true)
	if f.FocusedChild() != f.Elem("b") {
		t.Fatal("wheel down elsewhere should move focus on")
	}
}

func TestHiddenElements(t *testing.T) {
	var r result
	port := form.NewText("port", i18n.RawText("Port")).Required()
	f := form.New[account](
		form.NewCheckbox("active", i18n.RawText("Show port")),
		port,
		form.NewText("username", i18n.RawText("User")),
		form.Row(form.NewButton(i18n.RawText("Save"), form.Do(form.Submit), keys.Save())),
	).
		SetInitial(account{Port: "kept"}).
		OnSubmit(func(c *kit.Ctx, data account, err error) tea.Cmd {
			r.data, r.err = data, err
			r.called++
			return nil
		})
	port.Hide(true)
	h := kittest.New(t, f)
	if s := ansi.Strip(h.View()); strings.Contains(s, "Port") {
		t.Fatalf("hidden field drawn:\n%s", s)
	}
	h.Press("tab") // skips the port
	h.Type("ada")
	h.Press("ctrl+s")
	if r.called != 1 || r.err != nil || r.data.Username != "ada" || r.data.Port != "kept" {
		t.Fatalf("submit with hidden required field: %+v", r)
	}
	port.Hide(false)
	if s := ansi.Strip(h.View()); !strings.Contains(s, "Port") {
		t.Fatalf("shown field missing:\n%s", s)
	}
}
