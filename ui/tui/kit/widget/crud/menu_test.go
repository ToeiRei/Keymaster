// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud_test

import (
	"context"
	"slices"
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
)

type item struct{ ID int }

func TestMenuListsWhatTheSelectionAllows(t *testing.T) {
	i18n.SetLang("en")
	var ran []string
	name := func(f item) string { return "item" + string(rune('0'+f.ID)) }
	load := func(context.Context) ([]item, error) { return []item{{1}, {2}}, nil }
	l := crud.New(i18n.RawText("item"), i18n.RawText("items"), func(f item) int { return f.ID }, load).
		Columns(widget.Column[item]{i18n.RawText("Name"), layout.Flex(1), name, nil, nil}).
		Multi().
		Menu(
			crud.One(i18n.RawText("Rename"), key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "rename")), func(_ *kit.Ctx, f item) tea.Cmd {
				ran = append(ran, "rename "+name(f))
				return nil
			}),
			crud.Many(i18n.RawText("Pack"), key.NewBinding(key.WithKeys("z"), key.WithHelp("z", "pack")), func(_ *kit.Ctx, fs []item) tea.Cmd {
				for _, f := range fs {
					ran = append(ran, "pack "+name(f))
				}
				return nil
			}),
		)
	h := kittest.New(t, layout.NewRouter(l))
	h.Send(tea.WindowSizeMsg{Width: 80, Height: 20})
	h.Settle()
	screen := func() string { return ansi.Strip(h.View()) }
	if s := screen(); !strings.Contains(s, "Actions…") || strings.Contains(s, "Rename") || strings.Contains(s, "rename") {
		t.Fatalf("menu actions belong in the menu, not the bar or help:\n%s", s)
	}

	h.Press("m")
	if s := screen(); !strings.Contains(s, "1  Rename") || !strings.Contains(s, "2  Pack") {
		t.Fatalf("menu should list both actions with their keys:\n%s", s)
	}
	h.Press("enter")
	if !slices.Equal(ran, []string{"rename item1"}) {
		t.Fatalf("picking should run the action on the cursor row: %v", ran)
	}

	ran = nil
	h.Press("space")
	h.Press("down")
	h.Press("space")
	h.Press("m")
	if s := screen(); strings.Contains(s, "Rename") || !strings.Contains(s, "2  Pack") {
		t.Fatalf("one-record actions are off while several are checked, the others keep their number:\n%s", s)
	}
	h.Press("1") // rename's digit, off
	if len(ran) != 0 {
		t.Fatalf("an action that is off ran: %v", ran)
	}
	h.Press("2")
	if !slices.Equal(ran, []string{"pack item1", "pack item2"}) {
		t.Fatalf("pack should run on the checked records: %v", ran)
	}

	ran = nil
	h.Press("z") // the action's own key is not bound
	if len(ran) != 0 {
		t.Fatalf("menu actions have no list keys: %v", ran)
	}
}
