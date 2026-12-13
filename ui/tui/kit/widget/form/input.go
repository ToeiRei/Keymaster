// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
)

// textInput is the single line input behind [Text], [Parsed] and [Number].
type textInput[E any, V any] struct {
	Base[E, V]
	placeholder fmt.Stringer
	onEnter     func(c *kit.Ctx) tea.Cmd
	width       int
	allow       func(r rune) bool
	input       textinput.Model
	styles      *theme.Styles
	disabled    bool
}

func (t *textInput[E, V]) init(self *E, id string, label fmt.Stringer) {
	t.Init(self, id, label)
	t.input = newInput()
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

// Placeholder is shown while the input is empty.
func (t *textInput[E, V]) Placeholder(s fmt.Stringer) *E { t.placeholder = s; return t.self }

// Width fixes the natural width instead of one derived from the texts, e.g.
// for a compact search field.
func (t *textInput[E, V]) Width(n int) *E { t.width = n; return t.self }

// OnEnter replaces moving on to the next element on enter.
func (t *textInput[E, V]) OnEnter(fn func(c *kit.Ctx) tea.Cmd) *E { t.onEnter = fn; return t.self }

// Password masks the input.
func (t *textInput[E, V]) Password() *E { t.input.EchoMode = textinput.EchoPassword; return t.self }

// Allow drops typed and pasted characters fn rejects.
func (t *textInput[E, V]) Allow(fn func(r rune) bool) *E { t.allow = fn; return t.self }

// Text is the text as typed.
func (t *textInput[E, V]) Text() string { return t.input.Value() }

func (t *textInput[E, V]) Reset()          { t.input.SetValue("") }
func (t *textInput[E, V]) Focusable() bool { return !t.Disabled }

func (t *textInput[E, V]) Focused(*kit.Ctx) { t.input.Focus() }
func (t *textInput[E, V]) Blurred(*kit.Ctx) { t.input.Blur() }

func (t *textInput[E, V]) NaturalWidth() int {
	if t.width > 0 {
		return t.width
	}
	return max(t.TextWidth(), ansi.StringWidth(str(t.placeholder))+3, ansi.StringWidth(t.input.Value())+4, 24)
}

func (t *textInput[E, V]) Bindings(c *kit.Ctx) []kit.Binding {
	enter := nav(keys.NextEnter(), Next, false)
	if t.onEnter != nil {
		enter = kit.Binding{Key: keys.Submit(), Do: t.onEnter}
	}
	bs := []kit.Binding{
		enter,
		nav(keys.DownArrow(), Next, true),
		nav(keys.UpArrow(), Prev, true),
	}
	return append(bs, edges(inputEdges(t.input))...)
}

func (t *textInput[E, V]) filter(s string) string {
	if t.allow == nil {
		return s
	}
	return strings.Map(func(r rune) rune {
		if t.allow(r) {
			return r
		}
		return -1
	}, s)
}

func (t *textInput[E, V]) HandleKey(c *kit.Ctx, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if !edits(k, keyMapBindings(t.input.KeyMap)) {
		return false, nil
	}
	if t.filter(k.Text) != k.Text {
		return true, nil
	}
	return true, update(c, &t.input, k, textinput.Model.Update)
}

// Handle forwards pastes and the input's own messages.
func (t *textInput[E, V]) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	if paste, ok := msg.(tea.PasteMsg); ok {
		msg = tea.PasteMsg{Content: t.filter(paste.Content)}
	}
	return update(c, &t.input, msg, textinput.Model.Update)
}

func (t *textInput[E, V]) Render(c *kit.Ctx, w, h int) string {
	if st, off := c.Theme(), c.Disabled(); st != t.styles || off != t.disabled {
		t.styles, t.disabled = st, off
		t.input.SetStyles(inputStyles(st, off))
	}
	t.input.Placeholder = str(t.placeholder)
	t.input.SetWidth(max(1, w-ansi.StringWidth(t.input.Prompt)-1))
	return t.Frame(c, w, t.input.View())
}

// parseText parses the trimmed text; empty text is the zero value. Parse
// errors other than an [i18n.LocalizedError] become ErrInvalid.
func parseText[T any](s string, parse func(string) (T, error)) (T, error) {
	if s = strings.TrimSpace(s); s == "" {
		var zero T
		return zero, nil
	}
	return parseShown(s, parse)
}

// parseShown runs parse; errors other than an [i18n.LocalizedError] become
// ErrInvalid.
func parseShown[T any](s string, parse func(string) (T, error)) (T, error) {
	v, err := parse(s)
	if err == nil {
		return v, nil
	}
	var zero T
	if le, ok := errors.AsType[*i18n.LocalizedError](err); ok {
		return zero, le
	}
	return zero, ErrInvalid
}

func isZero[T any](v T) bool { return reflect.ValueOf(&v).Elem().IsZero() }
