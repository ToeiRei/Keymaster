// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget_test

import (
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
