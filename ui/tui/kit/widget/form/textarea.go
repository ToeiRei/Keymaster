// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// TextArea is a multi line text input growing with its content, by default
// from 2 to 5 lines.
type TextArea struct {
	Base[TextArea, string]
	placeholder fmt.Stringer
	minHeight   int
	maxHeight   int
	area        textarea.Model
	styles      *theme.Styles
	disabled    bool
}

// [TextArea] implements [Element]
var _ Element = (*TextArea)(nil)

// [TextArea] implements [Sizer]
var _ Sizer = (*TextArea)(nil)

// [TextArea] implements [kit.Keyed]
var _ kit.Keyed = (*TextArea)(nil)

// [TextArea] implements [kit.KeyEater]
var _ kit.KeyEater = (*TextArea)(nil)

// [TextArea] implements [kit.Handler]
var _ kit.Handler = (*TextArea)(nil)

// [TextArea] implements [kit.Focuser]
var _ kit.Focuser = (*TextArea)(nil)

// [TextArea] implements [kit.Disabler]
var _ kit.Disabler = (*TextArea)(nil)

func NewTextArea(id string, label fmt.Stringer) *TextArea {
	a := textarea.New()
	a.ShowLineNumbers = false
	a.MaxWidth = 0
	a.MaxHeight = 0
	t := &TextArea{minHeight: 2, maxHeight: 5, area: a}
	t.Init(t, id, label)
	return t
}

// Placeholder is shown while the area is empty.
func (t *TextArea) Placeholder(s fmt.Stringer) *TextArea { t.placeholder = s; return t }

// Lines sets how many lines the area shows, growing with its content.
func (t *TextArea) Lines(lo, hi int) *TextArea { t.minHeight, t.maxHeight = lo, hi; return t }

func (t *TextArea) Value() any      { return t.area.Value() }
func (t *TextArea) SetValue(v any)  { t.area.SetValue(toString(v)) }
func (t *TextArea) Reset()          { t.area.Reset() }
func (t *TextArea) Focusable() bool { return !t.Disabled }

func (t *TextArea) Focused(*kit.Ctx) { t.area.Focus() }
func (t *TextArea) Blurred(*kit.Ctx) { t.area.Blur() }

func (t *TextArea) NaturalWidth() int {
	return max(t.TextWidth(), ansi.StringWidth(str(t.placeholder))+3, 32)
}

// Bindings leave the area with ↑/↓ only from its first or last line and with
// ←/→ only from its very start or end.
func (t *TextArea) Bindings(c *kit.Ctx) []kit.Binding {
	var bs []kit.Binding
	first, last := t.area.Line() == 0, t.area.Line() >= t.area.LineCount()-1
	if first {
		bs = append(bs, nav(keys.UpArrow(), Prev, true))
	}
	if last {
		bs = append(bs, nav(keys.DownArrow(), Next, true))
	}
	value := t.area.Value()
	lastLine := value[strings.LastIndexByte(value, '\n')+1:]
	end := last && t.area.Column() >= utf8.RuneCountInString(lastLine)
	return append(bs, edges(first && t.area.Column() == 0, end)...)
}

func (t *TextArea) HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if !edits(k, keyMapBindings(t.area.KeyMap)) {
		return false, nil
	}
	return true, update(c, &t.area, k, textarea.Model.Update)
}

func (t *TextArea) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	return update(c, &t.area, msg, textarea.Model.Update)
}

func (t *TextArea) Render(c *kit.Ctx, w, h int) string {
	if st, off := c.Theme(), c.Disabled(); st != t.styles || off != t.disabled {
		t.styles, t.disabled = st, off
		t.area.SetStyles(areaStyles(st, off))
	}
	lines := max(1, t.minHeight, min(t.area.LineCount(), t.maxHeight))
	if frame := t.Top() + t.bottom(); frame > 0 {
		lines = min(lines, max(1, h-frame))
	}
	t.area.Placeholder = str(t.placeholder)
	t.area.SetWidth(w)
	t.area.SetHeight(lines)
	return t.Frame(c, w, t.area.View())
}

func areaStyles(st *theme.Styles, disabled bool) textarea.Styles {
	s := textarea.DefaultStyles(true)
	f, b := lookFor(st, false, true), lookFor(st, disabled, false)
	s.Focused.Text, s.Focused.Placeholder, s.Focused.Prompt = f.Value, f.Placeholder, f.Decor
	s.Focused.CursorLine = f.Value
	s.Blurred.Text, s.Blurred.Placeholder, s.Blurred.Prompt = b.Value, b.Placeholder, b.Decor
	s.Blurred.CursorLine = b.Value
	s.Cursor.Color = st.SelectedParent.GetForeground()
	s.Cursor.Blink = false
	return s
}
