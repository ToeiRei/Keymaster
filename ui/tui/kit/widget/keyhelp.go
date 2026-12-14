// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package widget holds reusable leaf components.
package widget

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
)

// KeyHelpPopupBelow is the window width below which Toggle opens the help
// as a fullscreen list instead of expanding inline.
const KeyHelpPopupBelow = 80

// KeyHelp shows the bindings that currently act (kit.App.Help). Clicking an
// entry triggers it like the key would. Key is its own toggle key; the short
// view always shows it last.
type KeyHelp struct {
	Expanded bool
	Key      key.Binding
	zones    []zone
	popup    kit.LayerID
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

func NewKeyHelp() *KeyHelp { return &KeyHelp{Key: keys.Help()} }

// Binding toggles the help on Key, typically as an app fallback.
func (k *KeyHelp) Binding() kit.Binding { return kit.Binding{Key: k.Key, Do: k.Toggle} }

// Toggle collapses the full view or closes the popup; otherwise it expands
// inline, or opens a fullscreen list on narrow windows.
func (k *KeyHelp) Toggle(c *kit.Ctx) tea.Cmd {
	switch {
	case k.popup != 0 && c.App().LayerOpen(k.popup):
		c.CloseLayer(k.popup)
		k.popup = 0
	case k.Expanded:
		k.Expanded = false
	case k.narrow(c):
		k.popup = c.Open(newHelpPopup(c.App().Help(), k.Key), kit.Fullscreen())
	default:
		k.Expanded = true
	}
	return nil
}

func (k *KeyHelp) narrow(c *kit.Ctx) bool {
	w, _ := c.App().Size()
	return w < KeyHelpPopupBelow
}

func (k *KeyHelp) Render(c *kit.Ctx, w, h int) string {
	k.zones = k.zones[:0]
	entries := flatten(c.App().Help())
	if k.Expanded {
		return k.full(c, entries, w)
	}
	return k.short(c, entries, w)
}

func flatten(groups []kit.HelpGroup) []zone {
	var entries []zone
	for _, g := range groups {
		for _, b := range g.Bindings {
			entries = append(entries, zone{group: g, binding: b})
		}
	}
	return entries
}

func (k *KeyHelp) entry(c *kit.Ctx, b kit.Binding) string {
	st := c.Theme()
	help := b.Key.Help()
	return st.HelpKey.Render(help.Key) + " " + st.HelpDesc.Render(help.Desc)
}

// short is one line of the bindings that are not Minor, the help key last.
func (k *KeyHelp) short(c *kit.Ctx, entries []zone, w int) string {
	entries = slices.DeleteFunc(slices.Clone(entries), func(z zone) bool { return z.binding.Minor })
	st := c.Theme()
	sep := st.HelpSep.Render(" • ")
	tail := st.HelpSep.Render(" …")
	sepW, tailW := lipgloss.Width(sep), lipgloss.Width(tail)

	var pinned *zone
	if i := slices.IndexFunc(entries, func(z zone) bool { return slices.Equal(z.binding.Key.Keys(), k.Key.Keys()) }); i >= 0 {
		pinned = &entries[i]
		entries = slices.Delete(slices.Clone(entries), i, i+1)
	}
	avail, pinItem, pinW := w, "", 0
	if pinned != nil {
		pinItem = k.entry(c, pinned.binding)
		pinW = lipgloss.Width(pinItem)
		avail = w - pinW
		if len(entries) > 0 {
			avail -= sepW
		}
		if avail < 0 {
			pinned.x0, pinned.x1 = 0, min(pinW, w)
			k.zones = append(k.zones, *pinned)
			return ansi.Truncate(pinItem, w, "…")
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
		if used+lead+itemW+reserve > avail {
			if used+tailW <= avail {
				line.WriteString(tail)
				used += tailW
			}
			break
		}
		if i > 0 {
			line.WriteString(sep)
		}
		z.x0, z.x1 = used+lead, used+lead+itemW
		k.zones = append(k.zones, z)
		line.WriteString(item)
		used += lead + itemW
	}
	if pinned != nil {
		if used > 0 {
			line.WriteString(sep)
			used += sepW
		}
		pinned.x0, pinned.x1 = used, used+pinW
		k.zones = append(k.zones, *pinned)
		line.WriteString(pinItem)
	}
	return line.String()
}

const fullGap = 2

// helpColumn is a run of entries in the full view, keys aligned.
type helpColumn struct {
	entries     []zone
	keyW, width int
}

// columns splits entries into columns of the given height, in order.
func columns(entries []zone, rows int) ([]helpColumn, int) {
	var cols []helpColumn
	total := 0
	for chunk := range slices.Chunk(entries, rows) {
		col := helpColumn{entries: chunk}
		descW := 0
		for _, z := range chunk {
			help := z.binding.Key.Help()
			col.keyW = max(col.keyW, lipgloss.Width(help.Key))
			descW = max(descW, lipgloss.Width(help.Desc))
		}
		col.width = col.keyW + 1 + descW
		if len(cols) > 0 {
			total += fullGap
		}
		total += col.width
		cols = append(cols, col)
	}
	return cols, total
}

// full fills columns top to bottom, left to right, with as few rows as the
// width allows.
func (k *KeyHelp) full(c *kit.Ctx, entries []zone, w int) string {
	if len(entries) == 0 {
		return ""
	}
	st := c.Theme()
	cols, _ := columns(entries, len(entries))
	for rows := 1; rows < len(entries); rows++ {
		if cs, total := columns(entries, rows); total <= w {
			cols = cs
			break
		}
	}
	lines := make([]strings.Builder, len(cols[0].entries))
	x := 0
	for j, col := range cols {
		if j > 0 {
			x += fullGap
		}
		for i, z := range col.entries {
			help := z.binding.Key.Help()
			cell := st.HelpKey.Width(col.keyW).Render(help.Key) + " " + st.HelpDesc.Render(help.Desc)
			cellW := lipgloss.Width(cell)
			if j > 0 {
				lines[i].WriteString(strings.Repeat(" ", fullGap))
			}
			lines[i].WriteString(cell)
			if j < len(cols)-1 {
				lines[i].WriteString(strings.Repeat(" ", col.width-cellW))
			}
			z.x0, z.x1, z.y = x, min(x+cellW, w), i
			k.zones = append(k.zones, z)
		}
		x += col.width
	}
	out := make([]string, len(lines))
	for i := range lines {
		out[i] = ansi.Truncate(lines[i].String(), w, "…")
	}
	return strings.Join(out, "\n")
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

// helpPopup lists the help entries fullscreen; enter or a click runs one.
type helpPopup struct {
	key  key.Binding
	list *List[zone]
}

// [helpPopup] implements [kit.Container]
var _ kit.Container = (*helpPopup)(nil)

// [helpPopup] implements [kit.Keyed]
var _ kit.Keyed = (*helpPopup)(nil)

// [helpPopup] implements [kit.Titled]
var _ kit.Titled = (*helpPopup)(nil)

func newHelpPopup(groups []kit.HelpGroup, toggle key.Binding) *helpPopup {
	entries := flatten(groups)
	keyW := 0
	for _, z := range entries {
		keyW = max(keyW, lipgloss.Width(z.binding.Key.Help().Key))
	}
	label := func(z zone) string {
		help := z.binding.Key.Help()
		return help.Key + strings.Repeat(" ", keyW-lipgloss.Width(help.Key)+1) + help.Desc
	}
	run := func(c *kit.Ctx, zs []zone) tea.Cmd {
		c.Close()
		if len(zs) == 0 {
			return nil
		}
		return zs[0].group.Run(zs[0].binding)
	}
	return &helpPopup{key: toggle, list: NewList(entries, label, run)}
}

func (p *helpPopup) Title() string               { return keys.Help().Help().Desc }
func (p *helpPopup) Children() []kit.Component   { return []kit.Component{p.list} }
func (p *helpPopup) FocusedChild() kit.Component { return p.list }

func (p *helpPopup) Bindings(c *kit.Ctx) []kit.Binding {
	closeHelp := func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }
	return []kit.Binding{
		{Key: keys.Close(), Do: closeHelp},
		{Key: p.key, Do: closeHelp},
	}
}

func (p *helpPopup) Render(c *kit.Ctx, w, h int) string {
	title := c.Theme().Title.Render(p.Title())
	return title + "\n" + c.RenderAt(p.list, 0, 1, w, max(0, h-1))
}
