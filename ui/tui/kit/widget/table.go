// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
)

type Column[T any] struct {
	Title fmt.Stringer
	// Width is fixed; 0 shares the remaining width with other 0 columns.
	Width int
	Value func(T) string
}

// Table shows rows with a header and a cursor. A click selects a row.
type Table[T any] struct {
	Columns []Column[T]
	Rows    []T
	Cursor  int
	kit.Disableable
	offset int
	// lastHeight is cached by Render for paging
	lastHeight int
}

func NewTable[T any](columns ...Column[T]) *Table[T] { return &Table[T]{Columns: columns} }

// SetRows replaces the rows and keeps the cursor in range.
func (t *Table[T]) SetRows(rows []T) {
	t.Rows = rows
	t.move(0)
}

// Selected returns the row under the cursor.
func (t *Table[T]) Selected() (T, bool) {
	if t.Cursor < 0 || t.Cursor >= len(t.Rows) {
		var zero T
		return zero, false
	}
	return t.Rows[t.Cursor], true
}

func (t *Table[T]) move(d int) {
	t.Cursor = max(0, min(len(t.Rows)-1, t.Cursor+d))
}

// page is the number of visible rows at the last render.
func (t *Table[T]) page() int { return max(1, t.lastHeight-1) }

func (t *Table[T]) Bindings(c *kit.Ctx) []kit.Binding {
	mv := func(d func() int) func(*kit.Ctx) tea.Cmd {
		return func(*kit.Ctx) tea.Cmd { t.move(d()); return nil }
	}
	return []kit.Binding{
		{Key: keys.LineUp(), Do: mv(func() int { return -1 })},
		{Key: keys.LineDown(), Do: mv(func() int { return 1 })},
		{Key: keys.PageUp(), Do: mv(func() int { return -t.page() }), Hidden: true},
		{Key: keys.PageDown(), Do: mv(func() int { return t.page() }), Hidden: true},
		{Key: keys.GotoTop(), Do: mv(func() int { return -len(t.Rows) }), Hidden: true},
		{Key: keys.GotoBottom(), Do: mv(func() int { return len(t.Rows) }), Hidden: true},
	}
}

// widths gives fixed columns their width and splits the rest evenly.
func (t *Table[T]) widths(w int) []int {
	ws := make([]int, len(t.Columns))
	free, flex := w-max(0, len(t.Columns)-1), 0
	for i, col := range t.Columns {
		if col.Width > 0 {
			ws[i] = min(col.Width, max(0, free))
			free -= ws[i]
		} else {
			flex++
		}
	}
	for i, col := range t.Columns {
		if col.Width == 0 {
			ws[i] = max(0, free/flex)
			free -= ws[i]
			flex--
		}
	}
	return ws
}

func cells(values []string, ws []int) string {
	parts := make([]string, len(values))
	for i, v := range values {
		v = ansi.Truncate(v, ws[i], "…")
		parts[i] = v + strings.Repeat(" ", max(0, ws[i]-ansi.StringWidth(v)))
	}
	return strings.Join(parts, " ")
}

func (t *Table[T]) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	t.lastHeight = h
	ws := t.widths(w)
	titles := make([]string, len(t.Columns))
	for i, col := range t.Columns {
		titles[i] = col.Title.String()
	}
	lines := []string{st.Title.Render(cells(titles, ws))}

	rows := max(0, h-1)
	if t.Cursor < t.offset {
		t.offset = t.Cursor
	}
	if t.Cursor >= t.offset+rows {
		t.offset = t.Cursor - rows + 1
	}
	t.offset = max(0, min(t.offset, len(t.Rows)-rows))

	focused, disabled := c.Focused(), c.Disabled()
	for i := t.offset; i < min(len(t.Rows), t.offset+rows); i++ {
		values := make([]string, len(t.Columns))
		for j, col := range t.Columns {
			values[j] = col.Value(t.Rows[i])
		}
		line := cells(values, ws)
		switch {
		case disabled:
			line = st.Muted.Render(line)
		case i == t.Cursor && focused:
			line = st.Selected.Render(line)
		case i == t.Cursor:
			line = st.SelectedParent.Render(line)
		}
		lines = append(lines, line)
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (t *Table[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	switch ev.Kind {
	case kit.MouseWheel:
		switch ev.Button {
		case tea.MouseWheelUp:
			t.move(-1)
		case tea.MouseWheelDown:
			t.move(1)
		}
		return true, nil
	case kit.MouseClick:
		i := t.offset + ev.Y - 1
		if ev.Button != tea.MouseLeft || ev.Y < 1 || i >= len(t.Rows) {
			return false, nil
		}
		t.Cursor = i
		return true, nil
	}
	return false, nil
}
