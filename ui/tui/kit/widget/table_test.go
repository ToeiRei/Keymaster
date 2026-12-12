// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
)

func squares() *widget.Table[int] {
	return widget.NewTable(
		widget.Column[int]{Title: i18n.RawText("N"), Width: 3, Value: func(i int) string { return fmt.Sprint(i) }},
		widget.Column[int]{Title: i18n.RawText("Square"), Value: func(i int) string { return fmt.Sprint(i * i) }},
	)
}

func TestTableScrollsAndClickMovesCursor(t *testing.T) {
	tb := squares()
	tb.SetItems([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	h := kittest.New(t, tb)
	h.Send(tea.WindowSizeMsg{Width: 20, Height: 4})
	h.Press("G")
	ls := lines(h)
	if !strings.HasPrefix(ls[0], " N   Square") || !strings.HasPrefix(ls[3], " 9   81") {
		t.Fatalf("table:\n%s", strings.Join(ls, "\n"))
	}
	h.Click(1, 1)
	if r, _ := tb.Current(); r != 7 {
		t.Fatalf("click moved to %d", r)
	}
}

func TestTableMultiWithGroups(t *testing.T) {
	var picked []int
	tb := squares()
	tb.Multi = true
	tb.OnActivate = func(c *kit.Ctx, items []int) tea.Cmd { picked = items; return nil }
	tb.SetGroups(func(i int) []widget.GroupKey {
		if i%2 == 0 {
			return []widget.GroupKey{{Key: "even", Title: i18n.RawText("Even")}}
		}
		return []widget.GroupKey{{Key: "odd", Title: i18n.RawText("Odd")}}
	})
	tb.SetItems([]int{1, 2, 3, 4})
	h := kittest.New(t, tb)
	wantRows(t, h, "table",
		"    N   Square",
		"[ ] ▾ Odd",
		"[ ] 1   1",
		"[ ] 3   9",
		"[ ] ▾ Even",
		"[ ] 2   4",
		"[ ] 4   16",
	)
	h.Click(1, 4)
	wantRows(t, h, "group box", "    N   Square", "[ ] ▾ Odd", "[ ] 1   1", "[ ] 3   9", "[x] ▾ Even")
	h.Click(8, 3)
	if fmt.Sprint(picked) != "[3]" {
		t.Fatalf("click on a row title: %v", picked)
	}
	h.Press("enter")
	if fmt.Sprint(picked) != "[2 4]" {
		t.Fatalf("enter: %v", picked)
	}
}

func TestDisabledTableIgnoresInput(t *testing.T) {
	tb := widget.NewTable(widget.Column[string]{Title: i18n.RawText("Name"), Value: str})
	tb.SetItems([]string{"a", "b"})
	tb.Disabled = true
	h := kittest.New(t, tb)
	h.Press("down")
	h.View()
	h.Click(1, 2)
	if r, _ := tb.Current(); r != "a" {
		t.Fatalf("disabled table moved: %q", r)
	}
}
