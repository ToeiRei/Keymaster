// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
)

type flag struct {
	ID int
	On bool
}

func TestTogglesKeepsFlagsAndDrags(t *testing.T) {
	i18n.SetLang("en")
	items := []flag{{1, false}, {2, false}, {3, false}, {4, true}}
	name := func(f flag) string { return "item" + string(rune('0'+f.ID)) }
	l := crud.NewLocal(i18n.RawText("item"), i18n.RawText("items"), func(f flag) int { return f.ID }, items).
		Columns(widget.Column[flag]{i18n.RawText("Name"), layout.Flex(1), name, nil, nil}).
		Toggles(func(f flag) bool { return f.On }, func(f flag, on bool) flag { f.On = on; return f })
	h := kittest.New(t, layout.NewRouter(l))
	h.Send(tea.WindowSizeMsg{Width: 60, Height: 20})
	h.Settle()
	row := func(id int) int {
		for y, line := range strings.Split(ansi.Strip(h.View()), "\n") {
			if strings.Contains(line, "item"+string(rune('0'+id))) {
				return y
			}
		}
		t.Fatalf("item%d not shown:\n%s", id, ansi.Strip(h.View()))
		return 0
	}
	on := func() []int {
		var ids []int
		for _, f := range l.Records() {
			if f.On {
				ids = append(ids, f.ID)
			}
		}
		return ids
	}
	y1, y3 := row(1), row(3)
	h.Click(1, y1)
	h.Send(tea.MouseMotionMsg{X: 1, Y: y3, Button: tea.MouseLeft})
	h.Send(tea.MouseReleaseMsg{X: 1, Y: y3, Button: tea.MouseLeft})
	if got := on(); len(got) != 4 {
		t.Fatalf("a drag over 1..3 should switch them on: %v", got)
	}
	h.Press("down") // the cursor is on item3 after the drag
	h.Press("space")
	if got := on(); len(got) != 3 || got[2] != 3 {
		t.Fatalf("space should switch item4 off: %v", got)
	}
}
