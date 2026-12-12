// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package widget holds reusable leaf components.
package widget

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/ui/tui/kit"
)

// KeyHelp shows the bindings that currently act (kit.App.Help). Clicking an
// entry triggers it like the key would.
type KeyHelp struct {
	Expanded bool
	zones    []zone
}

// [KeyHelp] implements [kit.Component]
var _ kit.Component = (*KeyHelp)(nil)

// [KeyHelp] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*KeyHelp)(nil)

type zone struct {
	x0, x1, y int
	group     kit.HelpGroup
	binding   kit.Binding
}

func NewKeyHelp() *KeyHelp { return &KeyHelp{} }

func (k *KeyHelp) Toggle() { k.Expanded = !k.Expanded }

func (k *KeyHelp) Render(c *kit.Ctx, w, h int) string {
	k.zones = k.zones[:0]
	groups := c.App().Help()
	if k.Expanded {
		return k.full(c, groups, w)
	}
	return k.short(c, groups, w)
}

func (k *KeyHelp) entry(c *kit.Ctx, b kit.Binding) string {
	st := c.Theme()
	help := b.Key.Help()
	return st.HelpKey.Render(help.Key) + " " + st.HelpDesc.Render(help.Desc)
}

func (k *KeyHelp) short(c *kit.Ctx, groups []kit.HelpGroup, w int) string {
	st := c.Theme()
	sep := st.HelpSep.Render(" • ")
	tail := st.HelpSep.Render(" …")
	sepW, tailW := lipgloss.Width(sep), lipgloss.Width(tail)

	var entries []zone
	for _, g := range groups {
		for _, b := range g.Bindings {
			entries = append(entries, zone{group: g, binding: b})
		}
	}
	var line strings.Builder
	used := 0
	for i, z := range entries {
		item := k.entry(c, z.binding)
		itemW := lipgloss.Width(item)
		lead, reserve := 0, tailW
		if i > 0 {
			lead = sepW
		}
		if i == len(entries)-1 {
			reserve = 0
		}
		if used+lead+itemW+reserve > w {
			if used+tailW <= w {
				line.WriteString(tail)
			}
			return line.String()
		}
		if i > 0 {
			line.WriteString(sep)
		}
		z.x0, z.x1 = used+lead, used+lead+itemW
		k.zones = append(k.zones, z)
		line.WriteString(item)
		used += lead + itemW
	}
	return line.String()
}

func (k *KeyHelp) full(c *kit.Ctx, groups []kit.HelpGroup, w int) string {
	st := c.Theme()
	const gap = 4
	var cols []string
	x := 0
	for _, g := range groups {
		keyW := 0
		for _, b := range g.Bindings {
			keyW = max(keyW, lipgloss.Width(b.Key.Help().Key))
		}
		lines := make([]string, len(g.Bindings))
		colW := 0
		for i, b := range g.Bindings {
			help := b.Key.Help()
			lines[i] = st.HelpKey.Width(keyW).Render(help.Key) + " " + st.HelpDesc.Render(help.Desc)
			colW = max(colW, lipgloss.Width(lines[i]))
		}
		lead := 0
		if len(cols) > 0 {
			lead = gap
		}
		if x+lead+colW > w {
			break
		}
		for i, b := range g.Bindings {
			k.zones = append(k.zones, zone{x + lead, x + lead + colW, i, g, b})
		}
		col := strings.Join(lines, "\n")
		if lead > 0 {
			col = lipgloss.JoinHorizontal(lipgloss.Top, strings.Repeat(" ", lead), col)
		}
		cols = append(cols, col)
		x += lead + colW
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cols...)
}

func (k *KeyHelp) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if ev.Kind != kit.MouseClick || ev.Button != tea.MouseLeft {
		return false, nil
	}
	for _, z := range k.zones {
		if ev.Y == z.y && ev.X >= z.x0 && ev.X < z.x1 {
			return true, z.group.Run(z.binding)
		}
	}
	return false, nil
}
