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
	// zones are the x range and line of each option
	zones [][3]int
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

// render draws texts with style(i) each. Side by side they wrap onto the
// next line where w runs out.
func (l *optionList) render(w int, texts []string, style func(i int) lipgloss.Style) string {
	var lines []string
	var line strings.Builder
	l.zones = l.zones[:0]
	x, y := 0, 0
	for i, t := range texts {
		t = ansi.Truncate(t, w, "…")
		tw := ansi.StringWidth(t)
		switch {
		case l.vertical && i > 0, !l.vertical && x > 0 && x+optionGap+tw > w:
			lines = append(lines, line.String())
			line.Reset()
			x, y = 0, y+1
		case x > 0:
			line.WriteString(strings.Repeat(" ", optionGap))
			x += optionGap
		}
		line.WriteString(style(i).Render(t))
		l.zones = append(l.zones, [3]int{x, x + tw, y})
		x += tw
	}
	return strings.Join(append(lines, line.String()), "\n")
}

// hit is the option at x, y of the body, or -1.
func (l *optionList) hit(x, y int) int {
	return slices.IndexFunc(l.zones, func(z [3]int) bool { return y == z[2] && x >= z[0] && x < z[1] })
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

// optionStyle is the style of an option: the one under the cursor of a
// focused element highlighted.
func optionStyle(c *kit.Ctx, cursor bool) lipgloss.Style {
	if cursor && c.Focused() && !c.Disabled() {
		return c.Theme().SelectedParent.Bold(true)
	}
	return LookOf(c).Value
}
