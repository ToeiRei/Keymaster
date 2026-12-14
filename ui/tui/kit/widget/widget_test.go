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
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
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

func TestKeyHelpShowsMinorOnlyExpanded(t *testing.T) {
	nop := func(*kit.Ctx) tea.Cmd { return nil }
	body := &keyed{bindings: []kit.Binding{
		{Key: key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "alpha")), Do: nop},
		{Key: key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort")), Do: nop, Minor: true},
	}}
	help := widget.NewKeyHelp()
	root := layout.NewStack(layout.Vertical,
		layout.Item{Comp: body, Size: layout.Flex(1)},
		layout.Item{Comp: help, Size: layout.Fit()},
	)
	h := kittest.New(t, root)
	if view := ansi.Strip(h.View()); !strings.Contains(view, "a alpha") || strings.Contains(view, "sort") {
		t.Fatalf("the short line shows a minor binding:\n%s", view)
	}
	help.Expanded = true
	if view := ansi.Strip(h.View()); !strings.Contains(view, "s sort") {
		t.Fatalf("the expanded help misses the minor binding:\n%s", view)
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

func numbered(n int, fired *string) []kit.Binding {
	var bs []kit.Binding
	for i := range n {
		k := fmt.Sprintf("k%d", i)
		bs = append(bs, kit.Binding{
			Key: key.NewBinding(key.WithKeys(k), key.WithHelp(k, fmt.Sprintf("desc %d", i))),
			Do:  func(*kit.Ctx) tea.Cmd { *fired = k; return nil },
		})
	}
	return bs
}

func TestKeyHelpPinsToggleLast(t *testing.T) {
	var fired string
	help := widget.NewKeyHelp()
	root := layout.NewStack(layout.Horizontal,
		layout.Item{Comp: &keyed{bindings: numbered(8, &fired)}, Size: layout.Fixed(1)},
		layout.Item{Comp: help, Size: layout.Fixed(40)},
	)
	h := kittest.New(t, root, kit.WithFallback(func(*kit.Ctx) []kit.Binding { return []kit.Binding{help.Binding()} }))
	line := strings.TrimRight(ansi.Strip(strings.Split(h.View(), "\n")[0])[1:], " ")
	if !strings.HasSuffix(line, "… • ? help") || len([]rune(line)) > 40 {
		t.Fatalf("toggle not pinned last: %q", line)
	}
	h.Click(1+len([]rune(line))-2, 0)
	if !help.Expanded {
		t.Fatalf("click on the pinned entry did not toggle")
	}
}

func TestKeyHelpFullFlowsIntoColumns(t *testing.T) {
	var fired string
	help := widget.NewKeyHelp()
	help.Expanded = true
	root := layout.NewStack(layout.Vertical,
		layout.Item{Comp: &keyed{bindings: numbered(10, &fired)}, Size: layout.Flex(1)},
		layout.Item{Comp: help, Size: layout.Fit()},
	)
	h := kittest.New(t, root)
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	// 10 entries of width 9 with gap 2: 5 columns of 2 rows fit 80
	first, second := lines[22], lines[23]
	if !strings.HasPrefix(first, "k0 desc 0  k2 desc 2") || !strings.HasPrefix(second, "k1 desc 1  k3 desc 3") ||
		!strings.Contains(first, "k8 desc 8") || !strings.Contains(second, "k9 desc 9") {
		t.Fatalf("columns:\n%s\n%s", first, second)
	}
	h.Click(strings.Index(second, "k3"), 23)
	if fired != "k3" {
		t.Fatalf("click in column 2: %q", fired)
	}
}

func TestKeyHelpPopupBelow80Columns(t *testing.T) {
	var fired string
	help := widget.NewKeyHelp()
	root := layout.NewStack(layout.Vertical,
		layout.Item{Comp: &keyed{bindings: numbered(4, &fired)}, Size: layout.Flex(1)},
		layout.Item{Comp: help, Size: layout.Fixed(1)},
	)
	h := kittest.New(t, root, kit.WithFallback(func(*kit.Ctx) []kit.Binding { return []kit.Binding{help.Binding()} }))
	h.Send(tea.WindowSizeMsg{Width: 60, Height: 20})

	for _, closeKey := range []string{"esc", "?"} {
		h.Press("?")
		if h.App.Layers() != 1 || help.Expanded {
			t.Fatalf("? should open the popup: layers=%d expanded=%v", h.App.Layers(), help.Expanded)
		}
		h.Press(closeKey)
		if h.App.Layers() != 0 {
			t.Fatalf("%s should close the popup", closeKey)
		}
	}

	h.Press("?")
	h.Press("down")
	h.Press("enter")
	if fired != "k1" || h.App.Layers() != 0 {
		t.Fatalf("enter: fired=%q layers=%d", fired, h.App.Layers())
	}

	h.Press("?")
	lines := strings.Split(ansi.Strip(h.View()), "\n")
	for y, l := range lines {
		if x := strings.Index(l, "k2 desc 2"); x >= 0 {
			h.Click(x, y)
			break
		}
	}
	if fired != "k2" || h.App.Layers() != 0 {
		t.Fatalf("click: fired=%q layers=%d", fired, h.App.Layers())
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
