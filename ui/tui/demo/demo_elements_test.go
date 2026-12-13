// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package demo

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

func TestDemoElements(t *testing.T) {
	f := newDemoElementsForm()
	var got *demoElements
	f.OnSubmit(func(_ *kit.Ctx, d demoElements, _ error) tea.Cmd { got = &d; return nil })
	h := kittest.New(t, f)
	for _, size := range [][2]int{{80, 24}, {40, 12}, {20, 6}} {
		h.Send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		h.View()
	}
	h.Send(tea.WindowSizeMsg{Width: 100, Height: 40})
	h.Press("ctrl+s")
	if got != nil || f.FocusedChild() != f.Elem("name") {
		t.Fatalf("empty required fields must block submit")
	}
	if s := ansi.Strip(h.View()); !strings.Contains(s, form.ErrRequired.Error()) {
		t.Fatalf("required error not shown:\n%s", s)
	}
	h.Type("Ada")
	f.Elem("port").SetValue(22)
	f.Elem("size").SetValue("M")
	h.Press("ctrl+s")
	if got == nil || got.Name != "Ada" || got.Port != 22 || got.Size != "M" {
		t.Fatalf("got %+v", got)
	}
}
