// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// showWidth caps the popup, so lines wrap instead of spanning a wide screen.
const showWidth = 100

type copied struct{ err error }

// shown lists keys as authorized_keys lines, wrapped and scrolling, so they
// can also be copied by hand. Copying is offered where there is a clipboard.
type shown struct {
	title   string
	keys    []string
	status  fmt.Stringer
	buttons *widget.Buttons
	// self addresses the copy result to the popup, also from button presses
	self *kit.Ctx
	// height is the last rendered body height, the bound for scrolling
	offset, height, total int
}

// [shown] implements [kit.Component]
var _ kit.Component = (*shown)(nil)

// [shown] implements [kit.Container]
var _ kit.Container = (*shown)(nil)

// [shown] implements [kit.Keyed]
var _ kit.Keyed = (*shown)(nil)

// [shown] implements [kit.Handler]
var _ kit.Handler = (*shown)(nil)

// [shown] implements [kit.Mounter]
var _ kit.Mounter = (*shown)(nil)

// [shown] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*shown)(nil)

// [shown] implements [kit.Titled]
var _ kit.Titled = (*shown)(nil)

// showKeys opens the authorized_keys lines of the records.
func (k *store) showKeys(c *kit.Ctx, rs []record) tea.Cmd {
	lines := make([]string, len(rs))
	for i, r := range rs {
		lines[i] = authorizedKey{r.key.Algorithm, r.key.Data, r.key.Comment}.String()
	}
	c.Open(newShown(subject(rs), lines))
	return nil
}

func newShown(title string, lines []string) *shown {
	s := &shown{title: title, keys: lines}
	var bs []widget.Button
	if !clipboard.Unsupported {
		bs = append(bs, widget.Button{Label: i18n.Text("public_key.btn_copy"), Press: s.copy})
	}
	bs = append(bs, widget.Button{
		Label:        i18n.Text("popup.ok"),
		Keys:         []key.Binding{keys.Close()},
		ClickOutside: true,
		Press:        func(c *kit.Ctx) tea.Cmd { c.Close(); return nil },
	})
	s.buttons = widget.NewButtons(bs...)
	return s
}

func (s *shown) Title() string { return s.title }

func (s *shown) Mount(c *kit.Ctx) tea.Cmd { s.self = c; return nil }

func (s *shown) copy(*kit.Ctx) tea.Cmd {
	if s.self == nil {
		return nil
	}
	text := strings.Join(s.keys, "\n")
	return s.self.Go(func(context.Context) tea.Msg { return copied{clipboard.WriteAll(text)} })
}

func (s *shown) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(copied); ok {
		s.status = i18n.Text("public_key.copied")
		if msg.err != nil {
			s.status = i18n.Text("public_key.copy_failed", msg.err)
		}
	}
	return nil
}

func (s *shown) Children() []kit.Component   { return []kit.Component{s.buttons} }
func (s *shown) FocusedChild() kit.Component { return s.buttons }

func (s *shown) scroll(by int) { s.offset = max(0, min(s.total-s.height, s.offset+by)) }

func (s *shown) Bindings(*kit.Ctx) []kit.Binding {
	by := func(n func() int) func(*kit.Ctx) tea.Cmd {
		return func(*kit.Ctx) tea.Cmd { s.scroll(n()); return nil }
	}
	return []kit.Binding{
		{Key: keys.Up(), Do: by(func() int { return -1 })},
		{Key: keys.Down(), Do: by(func() int { return 1 })},
		{Key: keys.PageUp(), Do: by(func() int { return -s.height })},
		{Key: keys.PageDown(), Do: by(func() int { return s.height })},
	}
}

func (s *shown) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if ev.Kind != kit.MouseWheel {
		return false, nil
	}
	switch ev.Button {
	case tea.MouseWheelUp:
		s.scroll(-1)
	case tea.MouseWheelDown:
		s.scroll(1)
	default:
		return false, nil
	}
	return true, nil
}

// lines wraps the keys to w, a blank line between them.
func (s *shown) lines(w int) []string {
	var out []string
	for i, k := range s.keys {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, strings.Split(ansi.Hardwrap(k, w, true), "\n")...)
	}
	return out
}

func (s *shown) Render(c *kit.Ctx, w, h int) string {
	st := c.Theme()
	lines := s.lines(min(w, showWidth))
	foot := 2 // gap and buttons
	status, statusWidth := "", 0
	if s.status != nil {
		statusWidth = min(ansi.StringWidth(s.status.String()), w, showWidth)
		status = st.Text.Width(statusWidth).Render(s.status.String())
		foot += 1 + lipgloss.Height(status)
	}
	s.total, s.height = len(lines), max(1, h-foot)
	if s.total > s.height {
		s.height = max(1, s.height-1) // the position
	}
	s.offset = max(0, min(s.offset, s.total-s.height))
	body := lines[s.offset:min(len(lines), s.offset+s.height)]
	width := 0
	for _, l := range body {
		width = max(width, ansi.StringWidth(l))
	}
	width = max(width, statusWidth, 24)
	top := st.Info.Render(strings.Join(body, "\n"))
	if s.total > s.height {
		width = max(width, min(w, showWidth))
		pos := fmt.Sprintf("%d-%d/%d", s.offset+1, s.offset+len(body), s.total)
		top = lipgloss.JoinVertical(lipgloss.Left, top, st.Muted.Width(width).Align(lipgloss.Right).Render(pos))
	}
	if status != "" {
		top = lipgloss.JoinVertical(lipgloss.Left, top, "", status)
	}
	top += "\n"
	return lipgloss.JoinVertical(lipgloss.Left, top, c.RenderAt(s.buttons, 0, lipgloss.Height(top), width, 1))
}
