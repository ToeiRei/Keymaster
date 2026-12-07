// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/form"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/kittest"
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
	f := form.New[account](
		form.Item("username", form.NewText(i18n.RawText("User"), i18n.RawText("name"))),
		form.Item("port", form.NewText(i18n.RawText("Port"), nil)),
		form.Item("active", form.NewCheckbox(i18n.RawText("Active"))),
		form.Item("group", form.NewPicker(i18n.RawText("Group"), func(c *kit.Ctx, current string, set func(string)) tea.Cmd {
			set(current + "+")
			return nil
		}, func(s string) string { return s })),
		form.Line(
			form.F("_cancel", form.NewButton(i18n.RawText("Cancel"), form.Do(form.Cancel), keys.Cancel())),
			form.F("_save", form.NewButton(i18n.RawText("Save"), form.Do(form.Submit), keys.Save())),
		),
	)
	f.OnSubmit = func(c *kit.Ctx, data account, err error) tea.Cmd {
		r.data, r.err = data, err
		r.called++
		return nil
	}
	return f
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
	f := newForm(&r)
	f.OnCancel = func(c *kit.Ctx) tea.Cmd { cancelled++; return nil }
	f.DiscardGuard = func(c *kit.Ctx, d func() tea.Cmd) tea.Cmd { guarded++; discard = d; return nil }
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
	if f.Changed() {
		t.Fatalf("reset kept changes: %+v", func() account { d, _ := f.Get(); return d }())
	}
	if f.FocusedChild() != f.Elem("username") {
		t.Fatalf("reset should focus the first element")
	}
}

func TestClickFocusesAndPresses(t *testing.T) {
	var r result
	f := newForm(&r)
	h := kittest.New(t, f)
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	find := func(s string) (int, int) {
		for y, l := range lines {
			if x := strings.Index(l, s); x >= 0 {
				return ansi.StringWidth(l[:x]), y
			}
		}
		t.Fatalf("%q not on screen:\n%s", s, strings.Join(lines, "\n"))
		return 0, 0
	}
	x, y := find("[ ] Active")
	h.Click(x, y)
	if f.FocusedChild() != f.Elem("active") || f.Elem("active").Value() != true {
		t.Fatalf("click on checkbox: focused=%v value=%v", f.FocusedChild() == f.Elem("active"), f.Elem("active").Value())
	}
	h.View()
	x, y = find("Save")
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
		form.Item("_q", form.NewLabel(i18n.RawText("Sure?"))),
		form.Line(
			form.F("_no", form.NewButton(i18n.RawText("No"), nil)),
			form.F("_yes", form.NewButton(i18n.RawText("Yes"), nil)),
		),
	)
	f.Compact, f.Align = true, form.Center
	h := kittest.New(t, f)
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	if got := strings.TrimRight(lines[0], " "); got != "    Sure?" && got != "   Sure?" {
		t.Fatalf("label not centred over the buttons: %q / %q", lines[0], lines[1])
	}
	if !strings.HasPrefix(lines[1], "[ No ] [ Yes ]") {
		t.Fatalf("buttons: %q", lines[1])
	}
}
