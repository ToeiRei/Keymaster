// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
)

// List is a scrollable single-choice list. Enter or a click selects.
type List[T any] struct {
	Items    []T
	Label    func(T) string
	Cursor   int
	OnSelect func(c *kit.Ctx, item T) tea.Cmd
	kit.Disableable
	offset int
}

func NewList[T any](items []T, label func(T) string, onSelect func(c *kit.Ctx, item T) tea.Cmd) *List[T] {
	return &List[T]{Items: items, Label: label, OnSelect: onSelect}
}

func (l *List[T]) move(d int) {
	l.Cursor = max(0, min(len(l.Items)-1, l.Cursor+d))
}

func (l *List[T]) selectCursor(c *kit.Ctx) tea.Cmd {
	if l.OnSelect == nil || l.Cursor < 0 || l.Cursor >= len(l.Items) {
		return nil
	}
	return l.OnSelect(c, l.Items[l.Cursor])
}

func (l *List[T]) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{
		{Key: keys.Up(), Do: func(*kit.Ctx) tea.Cmd { l.move(-1); return nil }},
		{Key: keys.Down(), Do: func(*kit.Ctx) tea.Cmd { l.move(1); return nil }},
		{Key: keys.Select(), Do: l.selectCursor},
		{Key: keys.GotoTop(), Do: func(*kit.Ctx) tea.Cmd { l.Cursor = 0; return nil }, Hidden: true},
		{Key: keys.GotoBottom(), Do: func(*kit.Ctx) tea.Cmd { l.Cursor = len(l.Items) - 1; return nil }, Hidden: true},
	}
}

func (l *List[T]) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	if l.Cursor < l.offset {
		l.offset = l.Cursor
	}
	if l.Cursor >= l.offset+h {
		l.offset = l.Cursor - h + 1
	}
	l.offset = max(0, min(l.offset, len(l.Items)-h))

	end := min(len(l.Items), l.offset+h)
	lines := make([]string, 0, end-l.offset)
	focused, disabled := c.Focused(), c.Disabled()
	for i := l.offset; i < end; i++ {
		text := l.Label(l.Items[i])
		switch {
		case disabled:
			text = st.Muted.Render(" " + text + " ")
		case i == l.Cursor && focused:
			text = st.Selected.Render(" " + text + " ")
		case i == l.Cursor:
			text = st.SelectedParent.Render(" " + text + " ")
		default:
			text = " " + text + " "
		}
		lines = append(lines, text)
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(strings.Join(lines, "\n"))
}

func (l *List[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	switch ev.Kind {
	case kit.MouseWheel:
		switch ev.Button {
		case tea.MouseWheelUp:
			l.move(-1)
		case tea.MouseWheelDown:
			l.move(1)
		}
		return true, nil
	case kit.MouseClick:
		i := l.offset + ev.Y
		if ev.Button != tea.MouseLeft || i < 0 || i >= len(l.Items) {
			return false, nil
		}
		l.Cursor = i
		return true, l.selectCursor(c)
	}
	return false, nil
}
