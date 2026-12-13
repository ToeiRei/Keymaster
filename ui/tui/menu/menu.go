// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package menu is the main menu: arrows move the cursor, enter selects. The
// entry of the page on display is marked apart from the cursor.
package menu

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

type Item struct {
	ID   string
	Name fmt.Stringer
	Sub  []Item
}

func Entry(id string, name fmt.Stringer, sub ...Item) Item { return Item{id, name, sub} }

type Menu struct {
	Items []Item
	// Active is the cursor path, Current the path of the page on display.
	Active   []int
	Current  []int
	OnSelect func(c *kit.Ctx, item Item) tea.Cmd

	offset int
	lines  [][]int
}

// [Menu] implements [kit.Component]
var _ kit.Component = (*Menu)(nil)

// [Menu] implements [kit.Keyed]
var _ kit.Keyed = (*Menu)(nil)

// [Menu] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Menu)(nil)

// [Menu] implements [kit.Titled]
var _ kit.Titled = (*Menu)(nil)

func New(items ...Item) *Menu { return &Menu{Items: items, Active: []int{0}} }

func (m *Menu) Title() string { return i18n.T("menu.window_title") }

// level returns the items of the deepest open level.
func (m *Menu) level() []Item {
	items := m.Items
	for _, i := range m.Active[:len(m.Active)-1] {
		items = items[i].Sub
	}
	return items
}

func (m *Menu) current() Item { return m.level()[m.Active[len(m.Active)-1]] }

func (m *Menu) move(d int) {
	last := len(m.Active) - 1
	m.Active[last] = max(0, min(len(m.level())-1, m.Active[last]+d))
}

func (m *Menu) open(c *kit.Ctx) tea.Cmd {
	item := m.current()
	if len(item.Sub) > 0 {
		m.Active = append(m.Active, 0)
		return nil
	}
	if m.OnSelect == nil {
		return nil
	}
	return m.OnSelect(c, item)
}

func (m *Menu) back() {
	if len(m.Active) > 1 {
		m.Active = m.Active[:len(m.Active)-1]
	}
}

func (m *Menu) Bindings(c *kit.Ctx) []kit.Binding {
	back := keys.LeftBack()
	back.SetEnabled(len(m.Active) > 1)
	return []kit.Binding{
		{Key: keys.Up(), Do: func(*kit.Ctx) tea.Cmd { m.move(-1); return nil }},
		{Key: keys.Down(), Do: func(*kit.Ctx) tea.Cmd { m.move(1); return nil }},
		{Key: keys.RightOpen(), Do: m.open},
		{Key: back, Do: func(*kit.Ctx) tea.Cmd { m.back(); return nil }},
	}
}

type row struct {
	path  []int
	depth int
	item  Item
	open  bool // on the active path with the selection further down
	sel   bool // the selected item
	cur   bool // the page on display
}

func (m *Menu) rows() []row {
	var rows []row
	var walk func(items []Item, prefix []int, active []int)
	walk = func(items []Item, prefix []int, active []int) {
		cur := -1
		if len(active) > 0 {
			cur = active[0]
		}
		for i, it := range items {
			path := append(slices.Clone(prefix), i)
			deeper := i == cur && len(active) > 1
			rows = append(rows, row{path, len(prefix), it, deeper, i == cur && len(active) == 1, slices.Equal(path, m.Current)})
			if deeper {
				walk(it.Sub, path, active[1:])
			}
		}
	}
	walk(m.Items, nil, m.Active)
	return rows
}

// NaturalWidth is the width the menu wants for its current state.
func (m *Menu) NaturalWidth() int {
	w := 0
	for _, r := range m.rows() {
		w = max(w, 2*r.depth+lipgloss.Width(r.item.Name.String()))
	}
	return w + 2
}

func (m *Menu) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	focused := c.Focused()
	rows := m.rows()

	lines := make([]string, len(rows))
	active := 0
	for i, r := range rows {
		if r.sel {
			active = i
		}
		mark := " "
		if r.cur {
			mark = st.SelectedParent.Render("▌")
		}
		indent := st.Muted.Render(strings.Repeat("│ ", r.depth))
		name := ansi.Truncate(r.item.Name.String(), max(0, w-1-2*r.depth), "…")
		lines[i] = mark + indent + rowStyle(st, r, focused).Render(name)
	}

	m.offset = 0
	if len(lines) > h {
		m.offset = max(0, min(active-h/2, len(lines)-h))
		lines = lines[m.offset : m.offset+h]
	}
	m.lines = m.lines[:0]
	for _, r := range rows[m.offset : m.offset+len(lines)] {
		m.lines = append(m.lines, r.path)
	}
	return strings.Join(lines, "\n")
}

func rowStyle(st *theme.Styles, r row, focused bool) lipgloss.Style {
	style := lipgloss.NewStyle()
	if len(r.item.Sub) > 0 {
		style = style.Underline(true).Italic(true)
	}
	switch {
	case r.sel && focused:
		return style.Inherit(st.Selected)
	case r.sel || r.open:
		return style.Inherit(st.SelectedParent)
	}
	return style
}

func (m *Menu) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	switch ev.Kind {
	case kit.MouseWheel:
		switch ev.Button {
		case tea.MouseWheelUp:
			m.move(-1)
		case tea.MouseWheelDown:
			m.move(1)
		}
		return true, nil
	case kit.MouseClick:
		if ev.Button != tea.MouseLeft || ev.Y < 0 || ev.Y >= len(m.lines) {
			return false, nil
		}
		path := m.lines[ev.Y]
		wasOpen := m.isOpen(path)
		m.Active = slices.Clone(path)
		if wasOpen {
			// clicking the parent of the open submenu closes it
			return true, nil
		}
		return true, m.open(c)
	}
	return false, nil
}

func (m *Menu) isOpen(path []int) bool {
	return len(m.Active) > len(path) && slices.Equal(m.Active[:len(path)], path)
}
