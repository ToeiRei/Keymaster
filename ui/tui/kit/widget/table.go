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
)

type Column[T any] struct {
	Title fmt.Stringer
	// Width is fixed; 0 shares the remaining width with other 0 columns.
	Width int
	Value func(T) string
}

// Table is a [List] with columns under a header line. Group rows span the
// width instead of a tree.
type Table[T any] struct {
	rows[Table[T], T]
	Columns []Column[T]
}

// [Table] implements [kit.Component]
var _ kit.Component = (*Table[any])(nil)

// [Table] implements [kit.Keyed]
var _ kit.Keyed = (*Table[any])(nil)

// [Table] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Table[any])(nil)

// [Table] implements [kit.Disabler]
var _ kit.Disabler = (*Table[any])(nil)

func NewTable[T any](columns ...Column[T]) *Table[T] {
	t := &Table[T]{Columns: columns}
	t.self, t.flatGroups = t, true
	t.SetItems(nil)
	return t
}

func (t *Table[T]) Bindings(c *kit.Ctx) []kit.Binding { return t.bindings(c) }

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
	ws := t.widths(max(0, w-t.lead(0)-2))
	titles := make([]string, len(t.Columns))
	for i, col := range t.Columns {
		titles[i] = col.Title.String()
	}
	lines := []string{strings.Repeat(" ", t.lead(0)) + c.Theme().Title.Render(" "+cells(titles, ws)+" ")}
	values := make([]string, len(t.Columns))
	lines = append(lines, t.lines(c, w, h-1, func(i, _ int) string {
		for j, col := range t.Columns {
			values[j] = col.Value(t.items[i])
		}
		return cells(values, ws)
	})...)
	return lipgloss.NewStyle().MaxWidth(w).Render(strings.Join(lines, "\n"))
}

func (t *Table[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	return t.mouse(c, ev, 1)
}
