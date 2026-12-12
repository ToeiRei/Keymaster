// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
)

type Button struct {
	Label fmt.Stringer
	// Keys press the button directly, wherever focus is in the row.
	Keys []key.Binding
	// makes a click outside the layer press this button.
	ClickOutside bool
	// Disabled buttons are skipped by focus and cannot be pressed.
	Disabled bool
	Press    func(c *kit.Ctx) tea.Cmd
}

// Buttons is a row of buttons: arrows/tab move, enter presses, click presses.
type Buttons struct {
	Items  []Button
	Focus  int
	Center bool
	kit.Disableable
	zones [][2]int
}

// [Buttons] implements [kit.Component]
var _ kit.Component = (*Buttons)(nil)

// [Buttons] implements [kit.Keyed]
var _ kit.Keyed = (*Buttons)(nil)

// [Buttons] implements [kit.Disabler]
var _ kit.Disabler = (*Buttons)(nil)

// [Buttons] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Buttons)(nil)

func NewButtons(items ...Button) *Buttons { return &Buttons{Items: items, Center: true} }

func (b *Buttons) press(c *kit.Ctx, i int) tea.Cmd {
	if i < 0 || i >= len(b.Items) || b.Items[i].Disabled || b.Items[i].Press == nil {
		return nil
	}
	b.Focus = i
	return b.Items[i].Press(c)
}

func (b *Buttons) move(d int) func(c *kit.Ctx) tea.Cmd {
	return func(c *kit.Ctx) tea.Cmd {
		n := len(b.Items)
		for i := 1; i <= n; i++ {
			if next := ((b.Focus+d*i)%n + n) % n; !b.Items[next].Disabled {
				b.Focus = next
				break
			}
		}
		return nil
	}
}

func (b *Buttons) Bindings(c *kit.Ctx) []kit.Binding {
	var bs []kit.Binding
	for i, it := range b.Items {
		if it.Disabled {
			continue
		}
		for _, k := range it.Keys {
			press := func(c *kit.Ctx) tea.Cmd { return b.press(c, i) }
			bs = append(bs, kit.Binding{Key: k, Do: press, ClickOutside: it.ClickOutside})
		}
	}
	if b.Focus >= 0 && b.Focus < len(b.Items) && !b.Items[b.Focus].Disabled {
		bs = append(bs, kit.Binding{Key: keys.Select(), Do: func(c *kit.Ctx) tea.Cmd { return b.press(c, b.Focus) }})
	}
	if len(b.Items) > 1 {
		next := key.NewBinding(key.WithKeys("right", "tab"), key.WithHelp("→/tab", keys.Next().Help().Desc))
		prev := key.NewBinding(key.WithKeys("left", "shift+tab"), key.WithHelp("←", keys.Prev().Help().Desc))
		bs = append(bs, kit.Binding{Key: next, Do: b.move(1)}, kit.Binding{Key: prev, Do: b.move(-1)})
	}

	return bs
}

func (b *Buttons) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	focused := c.Focused()
	parts := make([]string, len(b.Items))
	for i, it := range b.Items {
		style := st.Button
		switch {
		case it.Disabled:
			style = st.Muted
		case focused && i == b.Focus:
			style = st.ButtonFocused
		}
		parts[i] = style.Render("[ " + it.Label.String() + " ]")
	}
	row := strings.Join(parts, "  ")
	x := 0
	if b.Center {
		x = max(0, (w-lipgloss.Width(row))/2)
	}
	b.zones = b.zones[:0]
	for _, p := range parts {
		pw := lipgloss.Width(p)
		b.zones = append(b.zones, [2]int{x, x + pw})
		x += pw + 2
	}
	if b.Center {
		return lipgloss.PlaceHorizontal(w, lipgloss.Center, row)
	}
	return row
}

func (b *Buttons) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if ev.Kind != kit.MouseClick || ev.Button != tea.MouseLeft {
		return false, nil
	}
	for i, z := range b.zones {
		if ev.X >= z[0] && ev.X < z[1] {
			return true, b.press(c, i)
		}
	}
	return false, nil
}
