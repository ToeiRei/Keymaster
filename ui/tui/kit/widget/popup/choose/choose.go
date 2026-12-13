// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package choose is a popup to pick one item from a list.
package choose

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

type Popup[T any] struct {
	title     fmt.Stringer
	items     []T
	list      *widget.List[T]
	shortcuts []key.Binding
}

// [Popup] implements [kit.Component]
var _ kit.Component = (*Popup[any])(nil)

// [Popup] implements [kit.Container]
var _ kit.Container = (*Popup[any])(nil)

// [Popup] implements [kit.Keyed]
var _ kit.Keyed = (*Popup[any])(nil)

// [Popup] implements [kit.Titled]
var _ kit.Titled = (*Popup[any])(nil)

// New is a popup to pick one of items, shown with label:
//
//	choose.New(title, items, label).Current(i).Open(c, onPick)
func New[T any](title fmt.Stringer, items []T, label func(T) string) *Popup[T] {
	l := widget.NewList(items, label, func(c *kit.Ctx, picked []T) tea.Cmd { c.Resolve(picked[0]); return nil })
	return &Popup[T]{title: title, items: items, list: l}
}

// Shortcuts lets ks[i] pick the item at index i without moving there.
func (p *Popup[T]) Shortcuts(ks ...key.Binding) *Popup[T] { p.shortcuts = ks; return p }

// Current puts the cursor on the item at index i.
func (p *Popup[T]) Current(i int) *Popup[T] { p.list.SetCursor(i); return p }

// Open lets the user pick an item; onPick runs after the popup closed. esc
// closes without picking.
func (p *Popup[T]) Open(c *kit.Ctx, onPick func(T) tea.Cmd) kit.LayerID {
	return kit.OpenFor(c, p, onPick)
}

func (p *Popup[T]) Title() string { return p.title.String() }

func (p *Popup[T]) Children() []kit.Component   { return []kit.Component{p.list} }
func (p *Popup[T]) FocusedChild() kit.Component { return p.list }

func (p *Popup[T]) Bindings(c *kit.Ctx) []kit.Binding {
	bs := []kit.Binding{{Key: keys.Close(), Do: func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }, ClickOutside: true}}
	for i, k := range p.shortcuts[:min(len(p.shortcuts), len(p.items))] {
		item := p.items[i]
		bs = append(bs, kit.Binding{Key: k, Do: func(c *kit.Ctx) tea.Cmd { c.Resolve(item); return nil }, Hidden: true})
	}
	return bs
}

func (p *Popup[T]) Render(c *kit.Ctx, w, h int) string {
	title := c.Theme().Title.Render(p.title.String())
	width := lipgloss.Width(title)
	for _, it := range p.list.Items() {
		width = max(width, lipgloss.Width(p.list.Label(it))+2)
	}
	width = min(width, w)
	rows := max(1, min(len(p.list.Items()), h-2))
	return lipgloss.JoinVertical(lipgloss.Left, title, "", c.RenderAt(p.list, 0, 2, width, rows))
}
