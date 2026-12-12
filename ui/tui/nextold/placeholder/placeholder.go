// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package placeholder stands in for views not yet migrated to the kit.
package placeholder

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

type Page struct{ Name fmt.Stringer }

// [Page] implements [kit.Component]
var _ kit.Component = (*Page)(nil)

// [Page] implements [kit.Keyed]
var _ kit.Keyed = (*Page)(nil)

// [Page] implements [kit.Titled]
var _ kit.Titled = (*Page)(nil)

func New(name fmt.Stringer) *Page { return &Page{name} }

func (p *Page) Title() string { return p.Name.String() }

func (p *Page) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: keys.LeftBack(), Do: func(c *kit.Ctx) tea.Cmd {
		if r, ok := kit.Nearest[*layout.Router](c); ok {
			r.Pop()
		}
		return nil
	}}}
}

func (p *Page) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center,
		st.Title.Render(p.Name.String()),
		"",
		st.Muted.Width(min(w, 50)).Align(lipgloss.Center).Render(i18n.T("tui.not_migrated")),
	))
}
