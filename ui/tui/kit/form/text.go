// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/theme"
)

func str(s fmt.Stringer) string {
	if s == nil {
		return ""
	}
	return s.String()
}

func toString(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	}
	return fmt.Sprint(v)
}

func labelView(c *kit.Ctx, label string, w int) string {
	if label == "" {
		return ""
	}
	style := c.Theme().Muted
	if c.Focused() {
		style = c.Theme().SelectedParent.Bold(true)
	}
	return style.Render(ansi.Truncate(label, w, "…"))
}

// keyMapBindings lists the key.Binding fields of a bubbles key map.
func keyMapBindings(km any) []key.Binding {
	v := reflect.ValueOf(km)
	var bs []key.Binding
	for _, field := range v.Fields() {
		if b, ok := field.Interface().(key.Binding); ok {
			bs = append(bs, b)
		}
	}
	return bs
}

// edits reports keys a text field consumes: printable text and its own keys.
// Everything else (tab, esc, ctrl+s, ...) bubbles up to the form.
func edits(k tea.KeyPressMsg, bs []key.Binding) bool {
	printable := k.Text != "" && k.Mod&^tea.ModShift == 0
	for _, r := range k.Text {
		printable = printable && unicode.IsPrint(r)
	}
	return printable || key.Matches(k, bs...)
}

func nav(binding key.Binding, a Action, hidden bool) kit.Binding {
	return kit.Binding{Key: binding, Do: Do(a), Hidden: hidden}
}

// update forwards msg to an input and reports a changed value to the form.
func update[M interface{ Value() string }](c *kit.Ctx, m *M, msg tea.Msg, fn func(M, tea.Msg) (M, tea.Cmd)) tea.Cmd {
	before := (*m).Value()
	var cmd tea.Cmd
	*m, cmd = fn(*m, msg)
	if (*m).Value() != before {
		return tea.Batch(cmd, Changed(c))
	}
	return cmd
}

// Text is a single line text input.
type Text struct {
	Label       fmt.Stringer
	Placeholder fmt.Stringer
	Disabled    bool
	// OnEnter replaces moving on to the next element.
	OnEnter func(c *kit.Ctx) tea.Cmd
	// Width, when set, is the natural width instead of one derived from the
	// texts, e.g. for a compact search field.
	Width  int
	input  textinput.Model
	styles *theme.Styles
}

func NewText(label, placeholder fmt.Stringer) *Text {
	return &Text{Label: label, Placeholder: placeholder, input: newInput()}
}

func newInput() textinput.Model {
	in := textinput.New()
	in.Prompt = "> "
	// no suggestions; their default keys (tab) belong to the form
	in.KeyMap.AcceptSuggestion.SetEnabled(false)
	in.KeyMap.NextSuggestion.SetEnabled(false)
	in.KeyMap.PrevSuggestion.SetEnabled(false)
	return in
}

// Password masks the input.
func (t *Text) Password() *Text { t.input.EchoMode = textinput.EchoPassword; return t }

func (t *Text) Value() any      { return t.input.Value() }
func (t *Text) SetValue(v any)  { t.input.SetValue(toString(v)) }
func (t *Text) Reset()          { t.input.SetValue("") }
func (t *Text) Focusable() bool { return !t.Disabled }

func (t *Text) Focused(*kit.Ctx) { t.input.Focus() }
func (t *Text) Blurred(*kit.Ctx) { t.input.Blur() }

func (t *Text) NaturalWidth() int {
	if t.Width > 0 {
		return t.Width
	}
	return max(ansi.StringWidth(str(t.Label)), ansi.StringWidth(str(t.Placeholder))+3, ansi.StringWidth(t.input.Value())+4, 24)
}

func (t *Text) Bindings(c *kit.Ctx) []kit.Binding {
	enter := nav(keys.NextEnter(), Next, false)
	if t.OnEnter != nil {
		enter = kit.Binding{Key: keys.Submit(), Do: t.OnEnter}
	}
	bs := []kit.Binding{
		enter,
		nav(keys.DownArrow(), Next, true),
		nav(keys.UpArrow(), Prev, true),
	}
	return append(bs, edges(inputEdges(t.input))...)
}

// edges leaves a text field with ← at its start and → at its end.
func edges(atStart, atEnd bool) []kit.Binding {
	var bs []kit.Binding
	if atStart {
		bs = append(bs, nav(keys.LeftArrow(), Prev, true))
	}
	if atEnd {
		bs = append(bs, nav(keys.RightArrow(), Next, true))
	}
	return bs
}

func inputEdges(in textinput.Model) (atStart, atEnd bool) {
	return in.Position() == 0, in.Position() >= len([]rune(in.Value()))
}

func (t *Text) HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if t.Disabled || !edits(k, keyMapBindings(t.input.KeyMap)) {
		return false, nil
	}
	return true, update(c, &t.input, k, textinput.Model.Update)
}

// Handle forwards pastes and the input's own messages.
func (t *Text) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	return update(c, &t.input, msg, textinput.Model.Update)
}

func (t *Text) Render(c *kit.Ctx, w, h int) string {
	if st := c.Theme(); st != t.styles {
		t.styles = st
		t.input.SetStyles(inputStyles(st))
	}
	t.input.Placeholder = str(t.Placeholder)
	t.input.SetWidth(max(1, w-ansi.StringWidth(t.input.Prompt)-1))
	input := t.input.View()
	if label := labelView(c, str(t.Label), w); label != "" {
		return lipgloss.JoinVertical(lipgloss.Left, label, input)
	}
	return input
}

func inputStyles(st *theme.Styles) textinput.Styles {
	s := textinput.DefaultStyles(true)
	s.Focused = textinput.StyleState{Text: st.Text, Placeholder: st.Muted, Suggestion: st.Muted, Prompt: st.SelectedParent}
	s.Blurred = textinput.StyleState{Text: st.Muted, Placeholder: st.Muted, Suggestion: st.Muted, Prompt: st.Muted}
	s.Cursor.Color = st.SelectedParent.GetForeground()
	s.Cursor.Blink = false
	return s
}

// TextArea is a multi line text input growing from MinHeight to MaxHeight.
type TextArea struct {
	Label       fmt.Stringer
	Placeholder fmt.Stringer
	Disabled    bool
	MinHeight   int
	MaxHeight   int
	area        textarea.Model
	styles      *theme.Styles
}

func NewTextArea(label, placeholder fmt.Stringer, minHeight, maxHeight int) *TextArea {
	a := textarea.New()
	a.ShowLineNumbers = false
	a.MaxWidth = 0
	a.MaxHeight = 0
	return &TextArea{Label: label, Placeholder: placeholder, MinHeight: minHeight, MaxHeight: maxHeight, area: a}
}

func (t *TextArea) Value() any      { return t.area.Value() }
func (t *TextArea) SetValue(v any)  { t.area.SetValue(toString(v)) }
func (t *TextArea) Reset()          { t.area.Reset() }
func (t *TextArea) Focusable() bool { return !t.Disabled }

func (t *TextArea) Focused(*kit.Ctx) { t.area.Focus() }

func (t *TextArea) NaturalWidth() int {
	return max(ansi.StringWidth(str(t.Label)), ansi.StringWidth(str(t.Placeholder))+3, 32)
}
func (t *TextArea) Blurred(*kit.Ctx) { t.area.Blur() }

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
	lines := strings.Split(t.area.Value(), "\n")
	end := last && t.area.Column() >= len([]rune(lines[len(lines)-1]))
	return append(bs, edges(first && t.area.Column() == 0, end)...)
}

func (t *TextArea) HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if t.Disabled || !edits(k, keyMapBindings(t.area.KeyMap)) {
		return false, nil
	}
	return true, update(c, &t.area, k, textarea.Model.Update)
}

func (t *TextArea) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	return update(c, &t.area, msg, textarea.Model.Update)
}

func (t *TextArea) Render(c *kit.Ctx, w, h int) string {
	if st := c.Theme(); st != t.styles {
		t.styles = st
		t.area.SetStyles(areaStyles(st))
	}
	label := labelView(c, str(t.Label), w)
	lines := max(1, t.MinHeight, min(t.area.LineCount(), t.MaxHeight))
	if label != "" {
		lines = min(lines, max(1, h-1))
	}
	t.area.Placeholder = str(t.Placeholder)
	t.area.SetWidth(w)
	t.area.SetHeight(lines)
	if label != "" {
		return lipgloss.JoinVertical(lipgloss.Left, label, t.area.View())
	}
	return t.area.View()
}

func areaStyles(st *theme.Styles) textarea.Styles {
	s := textarea.DefaultStyles(true)
	s.Focused.Text, s.Focused.Placeholder, s.Focused.Prompt = st.Text, st.Muted, st.SelectedParent
	s.Focused.CursorLine = st.Text
	s.Blurred.Text, s.Blurred.Placeholder, s.Blurred.Prompt = st.Muted, st.Muted, st.Muted
	s.Blurred.CursorLine = st.Muted
	s.Cursor.Color = st.SelectedParent.GetForeground()
	s.Cursor.Blink = false
	return s
}
