// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
)

const optionGap = 2

// optionList lays out the options of Radio and CheckGroup side by side or
// one per line, and remembers where each is for clicks.
type optionList struct {
	vertical bool
	zones    [][2]int
}

func (l *optionList) width(texts []string) int {
	w := 0
	for i, t := range texts {
		tw := ansi.StringWidth(t)
		switch {
		case l.vertical:
			w = max(w, tw)
		case i > 0:
			w += optionGap + tw
		default:
			w = tw
		}
	}
	return w
}

// render draws texts with style(i) each.
func (l *optionList) render(w int, texts []string, style func(i int) lipgloss.Style) string {
	parts := make([]string, len(texts))
	l.zones = l.zones[:0]
	x := 0
	for i, t := range texts {
		t = ansi.Truncate(t, w, "…")
		parts[i] = style(i).Render(t)
		tw := ansi.StringWidth(t)
		l.zones = append(l.zones, [2]int{x, x + tw})
		if !l.vertical {
			x += tw + optionGap
		}
	}
	if l.vertical {
		return strings.Join(parts, "\n")
	}
	return ansi.Truncate(strings.Join(parts, strings.Repeat(" ", optionGap)), w, "…")
}

// hit is the option at x, y of the body, or -1.
func (l *optionList) hit(x, y int) int {
	if l.vertical {
		if y >= 0 && y < len(l.zones) && x < l.zones[y][1] {
			return y
		}
		return -1
	}
	if y != 0 {
		return -1
	}
	return slices.IndexFunc(l.zones, func(z [2]int) bool { return x >= z[0] && x < z[1] })
}

// bindings moves with the arrows along the list (move reports false at an
// end, then focus leaves) and across it to the previous or next element.
// With change a move changes the value.
func (l *optionList) bindings(move func(d int) bool, change bool) []kit.Binding {
	along := func(d int, a Action) func(c *kit.Ctx) tea.Cmd {
		return func(c *kit.Ctx) tea.Cmd {
			switch {
			case !move(d):
				return Act(c, a)
			case change:
				return Changed(c)
			}
			return nil
		}
	}
	back, fwd, prev, next := keys.LeftArrow(), keys.RightArrow(), keys.UpArrow(), keys.DownArrow()
	if l.vertical {
		back, fwd, prev, next = prev, next, back, fwd
	}
	return []kit.Binding{
		{Key: back, Do: along(-1, Prev), Hidden: true},
		{Key: fwd, Do: along(1, Next), Hidden: true},
		nav(prev, Prev, true),
		nav(next, Next, true),
		nav(keys.NextEnter(), Next, true),
	}
}

func optionText[T any](format func(T) string, v T) string {
	if format == nil {
		return toString(v)
	}
	return format(v)
}

// optionStyle is the style of an option: muted unless the element is
// focused, the one under the cursor highlighted.
func optionStyle(c *kit.Ctx, cursor bool) lipgloss.Style {
	st := c.Theme()
	switch {
	case !c.Focused():
		return st.Muted
	case cursor:
		return st.SelectedParent.Bold(true)
	}
	return st.Text
}
