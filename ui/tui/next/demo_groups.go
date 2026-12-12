// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package next

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/ui/tui/next/popups/message"
)

type demoHost struct {
	name, env string
	roles     []string
}

var demoHosts = []demoHost{
	{"web-1", "prod", []string{"web"}},
	{"db-1", "prod", []string{"db", "backup"}},
	{"web-2", "prod", []string{"web"}},
	{"stg-1", "staging", []string{"web", "db"}},
	{"build", "", nil},
	{"stg-2", "staging", []string{"web"}},
}

func byEnv(h demoHost) []widget.GroupKey {
	if h.env == "" {
		return []widget.GroupKey{{Key: "", Title: i18n.RawText("No environment")}}
	}
	return []widget.GroupKey{{Key: h.env, Title: i18n.RawText(strings.ToUpper(h.env[:1]) + h.env[1:])}}
}

func byRole(h demoHost) []widget.GroupKey {
	if len(h.roles) == 0 {
		return []widget.GroupKey{{Key: "", Title: i18n.RawText("untagged")}}
	}
	var gks []widget.GroupKey
	for _, r := range h.roles {
		gks = append(gks, widget.GroupKey{Key: r, Title: i18n.RawText(r)})
	}
	return gks
}

// demoGroups shows a list and a table, both grouped by environment, then
// role; a host with several roles shows in each.
type demoGroups struct {
	stack *layout.Stack
	list  *widget.List[demoHost]
	table *widget.Table[demoHost]
}

// [demoGroups] implements [kit.Component]
var _ kit.Component = (*demoGroups)(nil)

// [demoGroups] implements [kit.Container]
var _ kit.Container = (*demoGroups)(nil)

// [demoGroups] implements [kit.Keyed]
var _ kit.Keyed = (*demoGroups)(nil)

// [demoGroups] implements [kit.Titled]
var _ kit.Titled = (*demoGroups)(nil)

func newDemoGroups() *demoGroups {
	show := func(c *kit.Ctx, hs []demoHost) tea.Cmd {
		names := make([]string, len(hs))
		for i, h := range hs {
			names[i] = h.name
		}
		message.Open(c, message.Info, i18n.RawText("Activated: "+strings.Join(names, ", ")), nil)
		return nil
	}
	l := widget.NewList(demoHosts, func(h demoHost) string { return h.name }, show)
	l.Multi = true
	l.SetGroups(byEnv, byRole)

	t := widget.NewTable(
		widget.Column[demoHost]{Title: i18n.RawText("Host"), Width: 10, Value: func(h demoHost) string { return h.name }},
		widget.Column[demoHost]{Title: i18n.RawText("Roles"), Value: func(h demoHost) string { return strings.Join(h.roles, ", ") }},
	)
	t.Multi = true
	t.OnActivate = show
	t.SetGroups(byEnv, byRole)
	t.SetItems(demoHosts)

	s := layout.NewStack(layout.Horizontal,
		layout.Item{Comp: l, Size: layout.Fixed(24)},
		layout.Item{Comp: t, Size: layout.Flex(1)},
	)
	s.Gap = 2
	return &demoGroups{s, l, t}
}

func (d *demoGroups) Title() string               { return "Groups" }
func (d *demoGroups) Children() []kit.Component   { return []kit.Component{d.stack} }
func (d *demoGroups) FocusedChild() kit.Component { return d.stack }

func (d *demoGroups) Bindings(c *kit.Ctx) []kit.Binding {
	mode := "single"
	if !d.list.Multi {
		mode = "multi"
	}
	return []kit.Binding{
		{Key: keys.Back(), Do: func(c *kit.Ctx) tea.Cmd {
			if r, ok := kit.Nearest[*layout.Router](c); ok {
				r.Pop()
			}
			return nil
		}},
		{Key: keys.Next(), Do: func(*kit.Ctx) tea.Cmd { d.stack.Focus = 1 - d.stack.Focus; return nil }},
		{Key: key.NewBinding(key.WithKeys("ctrl+t"), key.WithHelp("ctrl+t", mode)), Do: func(*kit.Ctx) tea.Cmd {
			d.list.Multi, d.table.Multi = !d.list.Multi, !d.table.Multi
			return nil
		}},
	}
}

func (d *demoGroups) Render(c *kit.Ctx, w, h int) string {
	status := c.Theme().Muted.Render(fmt.Sprintf("list %d checked · table %d checked", d.list.CheckedCount(), d.table.CheckedCount()))
	return c.RenderAt(d.stack, 0, 0, w, max(0, h-2)) + "\n\n" + status
}
