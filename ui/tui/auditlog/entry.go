// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
)

// entry shows one audit entry, scrolling when it is taller than the window.
type entry struct {
	text   string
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

func openEntry(c *kit.Ctx, r record) { c.Open(&entry{text: entryText(r)}) }

func entryText(r record) string {
	e := r.entry
	field := func(label, value string) string { return i18n.T(label) + ": " + value }
	lines := []string{
		field("auditlog.col_time", e.Timestamp.Local().Format(time.DateTime)),
		field("auditlog.col_action", i18n.TAuditAction(e.Action)),
		field("auditlog.entry_action_code", e.Action),
		field("auditlog.col_user", e.Metadata.Hostuser),
		field("auditlog.entry_host", e.Metadata.Hostname),
		field("auditlog.entry_referrer", e.Metadata.Referer),
		field("auditlog.entry_id", fmt.Sprint(e.Id)),
		"",
		field("auditlog.entry_summary", r.details),
	}
	if len(e.Details) > 0 {
		lines = append(lines, "", i18n.T("auditlog.entry_fields")+":")
		for _, d := range e.Details {
			lines = append(lines, "  "+d.Key+": "+d.Value)
		}
	}
	return strings.Join(lines, "\n")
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
	lines := strings.Split(lipgloss.NewStyle().Width(min(w, max(40, lipgloss.Width(e.text)))).Render(e.text), "\n")
	e.height, e.total = h, len(lines)
	e.offset = max(0, min(e.offset, len(lines)-h))
	return c.Theme().Text.Render(strings.Join(lines[e.offset:min(len(lines), e.offset+h)], "\n"))
}
