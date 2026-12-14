// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"reflect"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// Element is a form field. Elements without a value (buttons, labels) return
// nil from Value and contribute nothing to the result.
type Element interface {
	kit.Component
	Value() any
	SetValue(v any)
	Reset()
	Focusable() bool
}

// Global is implemented by elements with keys that act anywhere in the form.
type Global interface {
	GlobalBindings() []kit.Binding
}

// Sizer reports the width an element needs; without it an element fills its
// share of the row. A width of 0 hides the element.
type Sizer interface {
	NaturalWidth() int
}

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
	return LookOf(c).Label.Render(ansi.Truncate(label, w, "…"))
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

func leftRight(prev, next bool) []kit.Binding {
	var bs []kit.Binding
	if next {
		bs = append(bs, nav(keys.DownArrow(), Next, true), nav(keys.RightArrow(), Next, true))
	}
	if prev {
		bs = append(bs, nav(keys.UpArrow(), Prev, true), nav(keys.LeftArrow(), Prev, true))
	}
	return bs
}

func leftClick(ev kit.MouseEvent) bool {
	return ev.Kind == kit.MouseClick && ev.Button == tea.MouseLeft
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

func inputStyles(st *theme.Styles, disabled bool) textinput.Styles {
	s := textinput.DefaultStyles(true)
	f, b := lookFor(st, false, true), lookFor(st, disabled, false)
	s.Focused = textinput.StyleState{Text: f.Value, Placeholder: f.Placeholder, Suggestion: f.Placeholder, Prompt: f.Decor}
	s.Blurred = textinput.StyleState{Text: b.Value, Placeholder: b.Placeholder, Suggestion: b.Placeholder, Prompt: b.Decor}
	s.Cursor.Color = st.SelectedParent.GetForeground()
	s.Cursor.Blink = false
	return s
}
