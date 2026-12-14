// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package choose is a popup to pick one item from a list.
package choose

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

type Popup[T any] struct {
	title     fmt.Stringer
	all       []T
	list      *widget.List[T]
	shortcuts []key.Binding
	grouped   bool
	search    bool
	query     string
}

// [Popup] implements [kit.Component]
var _ kit.Component = (*Popup[any])(nil)

// [Popup] implements [kit.Container]
var _ kit.Container = (*Popup[any])(nil)

// [Popup] implements [kit.Keyed]
var _ kit.Keyed = (*Popup[any])(nil)

// [Popup] implements [kit.KeyEater]
var _ kit.KeyEater = (*Popup[any])(nil)

// [Popup] implements [kit.Titled]
var _ kit.Titled = (*Popup[any])(nil)

// New is a popup to pick one of items, shown with label:
//
//	choose.New(title, items, label).Current(i).Open(c, onPick)
func New[T any](title fmt.Stringer, items []T, label func(T) string) *Popup[T] {
	l := widget.NewList(items, label, func(c *kit.Ctx, picked []T) tea.Cmd { c.Resolve(picked[0]); return nil })
	return &Popup[T]{title: title, all: items, list: l}
}

// Shortcuts lets ks[i] pick the item at index i without moving there.
func (p *Popup[T]) Shortcuts(ks ...key.Binding) *Popup[T] { p.shortcuts = ks; return p }

// Current puts the cursor on the item at index i.
func (p *Popup[T]) Current(i int) *Popup[T] { p.list.SetCursor(i); return p }

// Groups groups the items like [widget.List.Groups].
func (p *Popup[T]) Groups(groups ...widget.Group[T]) *Popup[T] {
	p.grouped = len(groups) > 0
	p.list.Groups(groups...)
	return p
}

// Search filters the items by what the user types, matching their labels;
// backspace takes the last character back. It turns Shortcuts off, so their
// keys type.
func (p *Popup[T]) Search() *Popup[T] {
	p.search = true
	p.list.Typing(true)
	return p
}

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
	if p.search {
		return bs
	}
	for i, k := range p.shortcuts[:min(len(p.shortcuts), len(p.all))] {
		item := p.all[i]
		bs = append(bs, kit.Binding{Key: k, Do: func(c *kit.Ctx) tea.Cmd { c.Resolve(item); return nil }, Hidden: true})
	}
	return bs
}

// HandleKey types into the search.
func (p *Popup[T]) HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if !p.search {
		return false, nil
	}
	switch {
	case k.String() == "backspace":
		if p.query == "" {
			return true, nil
		}
		r := []rune(p.query)
		p.query = string(r[:len(r)-1])
	case k.Text != "":
		p.query += k.Text
	default:
		return false, nil
	}
	p.filter()
	return true, nil
}

// filter shows the items whose label contains the query, ignoring case.
func (p *Popup[T]) filter() {
	q := strings.ToLower(p.query)
	var shown []T
	for _, it := range p.all {
		if strings.Contains(strings.ToLower(p.list.Label(it)), q) {
			shown = append(shown, it)
		}
	}
	p.list.SetItems(shown)
	p.list.SetCursor(0)
}

func (p *Popup[T]) Render(c *kit.Ctx, w, h int) string {
	title := c.Theme().Title.Render(p.title.String())
	width := lipgloss.Width(title)
	lead := 2
	if p.grouped {
		lead = 6
	}
	for _, it := range p.all {
		width = max(width, lipgloss.Width(p.list.Label(it))+lead)
	}
	head := []string{title, ""}
	if p.search {
		line := c.Theme().Dim.Render(i18n.T("crud.search_placeholder"))
		if p.query != "" {
			line = "/ " + p.query
		}
		head = append(head, line, "")
		width = max(width, lipgloss.Width(line))
	}
	width = min(width, w)
	rows := max(1, min(p.list.Rows(), h-len(head)))
	body := lipgloss.JoinVertical(lipgloss.Left, append(head, c.RenderAt(p.list, 0, len(head), width, rows))...)
	// as wide while searching as with all items
	return lipgloss.NewStyle().Width(width).Render(body)
}
