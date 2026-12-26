// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

const (
	// entryWidth caps the popup, so values wrap instead of spanning a wide
	// screen.
	entryWidth = 100
	// labelWidth caps the label column; longer labels wrap.
	labelWidth = 24
)

// entry shows one audit entry as tables under headings, scrolling when it
// is taller than the window.
type entry struct {
	r      record
	offset int
	// height is the last rendered height, the bound for scrolling
	height, total int
}

// [entry] implements [kit.Component]
var _ kit.Component = (*entry)(nil)

// [entry] implements [kit.Keyed]
var _ kit.Keyed = (*entry)(nil)

// [entry] implements [kit.Titled]
var _ kit.Titled = (*entry)(nil)

func openEntry(c *kit.Ctx, r record) { c.Open(&entry{r: r}) }

// lines lays the sections out at most w wide; all tables share one label
// column.
func (e *entry) lines(st *theme.Styles, w int) []string {
	sections := auditdisplay.Entry(e.r.entry, e.r.sections)
	lw := 0
	for i, s := range sections {
		s.Rows = slices.DeleteFunc(slices.Clone(s.Rows), func(r client.AuditLogDetail) bool { return r.Value == "" })
		sections[i] = s
		for _, r := range s.Rows {
			lw = max(lw, ansi.StringWidth(r.Key))
		}
	}
	lw = min(lw, labelWidth)
	const indent, gap = 2, 2
	var out []string
	for _, s := range sections {
		if len(s.Rows) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		pad := ""
		if s.Heading != "" {
			out = append(out, st.SectionTitle.Render(s.Heading))
			pad = strings.Repeat(" ", indent)
		}
		// per section: a second render at the measured width must wrap alike
		vw := max(1, w-len(pad)-lw-gap)
		for _, r := range s.Rows {
			label := strings.Split(lipgloss.NewStyle().Width(lw).Render(r.Key), "\n")
			value := strings.Split(lipgloss.NewStyle().Width(min(vw, ansi.StringWidth(r.Value))).Render(r.Value), "\n")
			for i := range max(len(label), len(value)) {
				var l, v string
				if i < len(label) {
					l = label[i]
				}
				if i < len(value) {
					v = value[i]
				}
				l += strings.Repeat(" ", lw-ansi.StringWidth(l))
				out = append(out, pad+st.Muted.Render(l)+strings.Repeat(" ", gap)+st.Text.Render(v))
			}
		}
	}
	return out
}

func (e *entry) Title() string { return i18n.T("auditlog.entry_title") }

func (e *entry) Bindings(*kit.Ctx) []kit.Binding {
	scroll := func(by func() int) func(*kit.Ctx) tea.Cmd {
		return func(*kit.Ctx) tea.Cmd {
			e.offset = max(0, min(e.total-e.height, e.offset+by()))
			return nil
		}
	}
	return []kit.Binding{
		{Key: keys.Close(), Do: func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }, ClickOutside: true},
		{Key: keys.Up(), Do: scroll(func() int { return -1 })},
		{Key: keys.Down(), Do: scroll(func() int { return 1 })},
		{Key: keys.PageUp(), Do: scroll(func() int { return -e.height })},
		{Key: keys.PageDown(), Do: scroll(func() int { return e.height })},
		{Key: key.NewBinding(key.WithKeys("space")), Do: scroll(func() int { return e.height }), Hidden: true},
	}
}

func (e *entry) Render(c *kit.Ctx, w, h int) string {
	lines := e.lines(c.Theme(), min(w, entryWidth))
	e.height, e.total = h, len(lines)
	e.offset = max(0, min(e.offset, len(lines)-h))
	return strings.Join(lines[e.offset:min(len(lines), e.offset+h)], "\n")
}
