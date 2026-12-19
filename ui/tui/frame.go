// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

const logoTitle = "🔑 Keymaster"

func rule(c *kit.Ctx, w int) string {
	return lipgloss.NewStyle().Foreground(c.Theme().Palette.Border).Render(strings.Repeat("─", w))
}

// header shows the title, the version, the database (label) and a subtitle
// translated at render time.
type header struct{ title, label, subtitleKey string }

// [header] implements [kit.Component]
var _ kit.Component = (*header)(nil)

func (hd *header) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	top := st.Title.Render(hd.title) + st.Muted.Render(" ("+buildvars.Version+")")
	if hd.label != "" {
		top += "  " + st.Info.Render(hd.label)
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		top,
		st.Muted.Render(i18n.T(hd.subtitleKey)),
		rule(c, w),
	)
}

// headerHeight hides the header on short terminals.
func headerHeight(_, total int) int {
	if total >= 14 {
		return 3
	}
	return 0
}

type footer struct{ help *widget.KeyHelp }

// [footer] implements [kit.Component]
var _ kit.Component = (*footer)(nil)

// [footer] implements [kit.Container]
var _ kit.Container = (*footer)(nil)

func (f *footer) Children() []kit.Component   { return []kit.Component{f.help} }
func (f *footer) FocusedChild() kit.Component { return nil }

func (f *footer) Render(c *kit.Ctx, w, h int) string {
	return lipgloss.JoinVertical(lipgloss.Left, rule(c, w), c.RenderAt(f.help, 0, 1, w, max(0, h-1)))
}
