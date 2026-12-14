// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package choose is a popup to pick one item from a list.
package choose

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

type Popup[T any] struct {
	title     fmt.Stringer
	all       []T
	list      *widget.List[T]
	table     *widget.Table[T]
	columns   []widget.Column[T]
	shortcuts []key.Binding
	groups    []widget.Group[T]
	current   int
	search    bool
	query     string
}

// view is what the popup shows: the list, or the table with Columns.
type view[T any] interface {
	kit.Component
	SetItems(items []T)
	SetCursor(i int)
	Rows() int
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
	l := widget.NewList(items, label, resolve[T])
	return &Popup[T]{title: title, all: items, list: l}
}

func resolve[T any](c *kit.Ctx, picked []T) tea.Cmd { c.Resolve(picked[0]); return nil }

// Shortcuts lets ks[i] pick the item at index i without moving there.
func (p *Popup[T]) Shortcuts(ks ...key.Binding) *Popup[T] { p.shortcuts = ks; return p }

// Current puts the cursor on the item at index i.
func (p *Popup[T]) Current(i int) *Popup[T] {
	p.current = i
	p.view().SetCursor(i)
	return p
}

// Columns shows the items in a table with these columns instead of the
// label; columns of width 0 are as wide as their widest value.
func (p *Popup[T]) Columns(cols ...widget.Column[T]) *Popup[T] {
	p.columns = cols
	p.table = widget.NewTable(slices.Clone(cols)...).OnActivate(resolve[T]).Groups(p.groups...).Typing(p.search)
	p.table.SetItems(p.all)
	p.table.SetCursor(p.current)
	return p
}

// Groups groups the items like [widget.List.Groups].
func (p *Popup[T]) Groups(groups ...widget.Group[T]) *Popup[T] {
	p.groups = groups
	p.list.Groups(groups...)
	if p.table != nil {
		p.table.Groups(groups...)
	}
	return p
}

// Search filters the items by what the user types, matching their labels
// (with Columns, the text of every column); backspace takes the last
// character back. It turns Shortcuts off, so their keys type.
func (p *Popup[T]) Search() *Popup[T] {
	p.search = true
	p.list.Typing(true)
	if p.table != nil {
		p.table.Typing(true)
	}
	return p
}

// Open lets the user pick an item; onPick runs after the popup closed. esc
// closes without picking.
func (p *Popup[T]) Open(c *kit.Ctx, onPick func(T) tea.Cmd) kit.LayerID {
	return kit.OpenFor(c, p, onPick)
}

func (p *Popup[T]) view() view[T] {
	if p.table != nil {
		return p.table
	}
	return p.list
}

func (p *Popup[T]) Title() string { return p.title.String() }

func (p *Popup[T]) Children() []kit.Component   { return []kit.Component{p.view()} }
func (p *Popup[T]) FocusedChild() kit.Component { return p.view() }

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

// text is what the search matches in an item.
func (p *Popup[T]) text(it T) string {
	if p.table == nil {
		return p.list.Label(it)
	}
	parts := make([]string, len(p.columns))
	for i, col := range p.columns {
		parts[i] = col.Value(it)
	}
	return strings.Join(parts, " ")
}

// filter shows the items whose text contains the query, ignoring case.
func (p *Popup[T]) filter() {
	q := strings.ToLower(p.query)
	var shown []T
	for _, it := range p.all {
		if strings.Contains(strings.ToLower(p.text(it)), q) {
			shown = append(shown, it)
		}
	}
	p.view().SetItems(shown)
	p.view().SetCursor(0)
}

// natural is the width the items need: the widest label, or the columns
// sized to their widest value, which it sets on the table.
func (p *Popup[T]) natural(st *theme.Styles) int {
	lead := 2
	if len(p.groups) > 0 {
		lead = 6
	}
	if p.table == nil {
		width := 0
		for _, it := range p.all {
			width = max(width, lipgloss.Width(p.list.Label(it))+lead)
		}
		return width
	}
	width := 2 + len(p.columns) - 1
	for i, col := range p.columns {
		w := col.Width
		if w == 0 {
			w = lipgloss.Width(col.Title.String())
			for _, it := range p.all {
				v := col.Value(it)
				if col.Cell != nil {
					v = col.Cell(st, it)
				}
				w = max(w, lipgloss.Width(v))
			}
		}
		p.table.Columns[i].Width = w
		width += w
	}
	return width
}

func (p *Popup[T]) Render(c *kit.Ctx, w, h int) string {
	title := c.Theme().Title.Render(p.title.String())
	width := max(lipgloss.Width(title), p.natural(c.Theme()))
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
	v := p.view()
	n := v.Rows()
	if p.table != nil {
		n++ // the header
	}
	rows := max(1, min(n, h-len(head)))
	body := lipgloss.JoinVertical(lipgloss.Left, append(head, c.RenderAt(v, 0, len(head), width, rows))...)
	// as wide while searching as with all items
	return lipgloss.NewStyle().Width(width).Render(body)
}
