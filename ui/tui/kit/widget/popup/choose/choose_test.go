// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package choose_test

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
)

// opener opens its popup on "o" and keeps what was picked.
type opener struct {
	popup  func() *choose.Popup[string]
	picked string
}

// [opener] implements [kit.Keyed]
var _ kit.Keyed = (*opener)(nil)

func (o *opener) Render(*kit.Ctx, int, int) string { return "base" }

func (o *opener) Bindings(*kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: key.NewBinding(key.WithKeys("o")), Do: func(c *kit.Ctx) tea.Cmd {
		o.popup().Open(c, func(s string) tea.Cmd { o.picked = s; return nil })
		return nil
	}}}
}

func start(t *testing.T, popup func() *choose.Popup[string]) (*kittest.Harness, *opener) {
	t.Helper()
	i18n.SetLang("en")
	o := &opener{popup: popup}
	h := kittest.New(t, o)
	h.Send(tea.WindowSizeMsg{Width: 60, Height: 20})
	h.Press("o")
	return h, o
}

// frameWidth is the width of the popup's top border.
func frameWidth(h *kittest.Harness) int {
	for line := range strings.SplitSeq(ansi.Strip(h.View()), "\n") {
		if strings.Contains(line, "┌") {
			return len([]rune(strings.TrimSpace(line)))
		}
	}
	return 0
}

var names = []string{"alpha", "jade", "kilo", "juliet"}

func identity(s string) string { return s }

func TestSearchFiltersAndPicks(t *testing.T) {
	h, o := start(t, func() *choose.Popup[string] {
		return choose.New(i18n.RawText("Pick"), names, identity).Search()
	})
	before := frameWidth(h)
	h.Type("k") // leaves only kilo, the shortest
	if w := frameWidth(h); w != before {
		t.Fatalf("the popup width changed while searching: %d, then %d", before, w)
	}
	h.Press("backspace")
	h.Type("j") // types, does not move down
	h.Type("u")
	s := ansi.Strip(h.View())
	if !strings.Contains(s, "/ ju") || strings.Contains(s, "jade") || !strings.Contains(s, "juliet") {
		t.Fatalf("search should show only juliet:\n%s", s)
	}
	h.Press("backspace")
	if s := ansi.Strip(h.View()); !strings.Contains(s, "jade") || strings.Contains(s, "kilo") {
		t.Fatalf("backspace should widen the search to j:\n%s", s)
	}
	h.Press("down")
	h.Press("enter")
	if o.picked != "juliet" {
		t.Fatalf("picked %q, want juliet", o.picked)
	}
}

func TestWithoutSearchLettersMove(t *testing.T) {
	h, o := start(t, func() *choose.Popup[string] { return choose.New(i18n.RawText("Pick"), names, identity) })
	h.Press("j")
	h.Press("enter")
	if o.picked != "jade" {
		t.Fatalf("j should move down: picked %q", o.picked)
	}
}

func TestGroups(t *testing.T) {
	byLetter := func(s string) []widget.GroupKey {
		return []widget.GroupKey{{Key: s[:1], Title: i18n.RawText(strings.ToUpper(s[:1]) + " names")}}
	}
	h, o := start(t, func() *choose.Popup[string] {
		return choose.New(i18n.RawText("Pick"), names, identity).Groups(byLetter).Current(2)
	})
	s := ansi.Strip(h.View())
	if !strings.Contains(s, "J names") || !strings.Contains(s, "K names") || !strings.Contains(s, "juliet") {
		t.Fatalf("groups or their items are missing:\n%s", s)
	}
	h.Press("enter")
	if o.picked != "kilo" {
		t.Fatalf("Current should put the cursor on kilo: picked %q", o.picked)
	}
}

func TestSearchTurnsShortcutsOff(t *testing.T) {
	h, o := start(t, func() *choose.Popup[string] {
		return choose.New(i18n.RawText("Pick"), []string{"web1", "web2"}, identity).
			Shortcuts(key.NewBinding(key.WithKeys("1")), key.NewBinding(key.WithKeys("2"))).Search()
	})
	h.Type("2") // types instead of picking web2
	if o.picked != "" || !strings.Contains(ansi.Strip(h.View()), "/ 2") {
		t.Fatalf("a shortcut picked while searching: %q\n%s", o.picked, ansi.Strip(h.View()))
	}
	h.Press("enter")
	if o.picked != "web2" {
		t.Fatalf("picked %q, want web2", o.picked)
	}
}

func TestColumnsSearchEveryColumn(t *testing.T) {
	notes := map[string]string{"alpha": "first", "jade": "green stone", "kilo": "", "juliet": "romeo's"}
	h, o := start(t, func() *choose.Popup[string] {
		return choose.New(i18n.RawText("Pick"), names, identity).Columns(
			widget.Column[string]{Title: i18n.RawText("Name"), Value: identity},
			widget.Column[string]{Title: i18n.RawText("Note"), Value: func(s string) string { return notes[s] }},
		).Search()
	})
	s := ansi.Strip(h.View())
	if !strings.Contains(s, "Name") || !strings.Contains(s, "Note") || !strings.Contains(s, "green stone") {
		t.Fatalf("the table misses its header or a column:\n%s", s)
	}
	h.Type("stone") // only in the second column
	if s := ansi.Strip(h.View()); strings.Contains(s, "alpha") || !strings.Contains(s, "jade") {
		t.Fatalf("search should match the note column:\n%s", s)
	}
	h.Press("enter")
	if o.picked != "jade" {
		t.Fatalf("picked %q, want jade", o.picked)
	}
}
