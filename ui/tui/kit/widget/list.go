// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package widget

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// List is a scrollable list of items, optionally grouped and with
// checkboxes (Multi). Without OnActivate it is read-only.
type List[T any] struct {
	rows[List[T], T]
	Label func(T) string
}

// [List] implements [kit.Component]
var _ kit.Component = (*List[any])(nil)

// [List] implements [kit.Keyed]
var _ kit.Keyed = (*List[any])(nil)

// [List] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*List[any])(nil)

// [List] implements [kit.Disabler]
var _ kit.Disabler = (*List[any])(nil)

func NewList[T any](items []T, label func(T) string, onActivate func(c *kit.Ctx, items []T) tea.Cmd) *List[T] {
	l := &List[T]{Label: label}
	l.self, l.onActivate = l, onActivate
	l.SetItems(items)
	return l
}

func (l *List[T]) Bindings(c *kit.Ctx) []kit.Binding { return l.bindings(c) }

func (l *List[T]) Render(c *kit.Ctx, w, h int) string {
	lines := l.lines(c, w, h, func(i, tw int) string { return ansi.Truncate(l.Label(l.items[i]), tw, "…") })
	return lipgloss.NewStyle().MaxWidth(w).Render(strings.Join(lines, "\n"))
}

func (l *List[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	return l.mouse(c, ev, 0)
}
