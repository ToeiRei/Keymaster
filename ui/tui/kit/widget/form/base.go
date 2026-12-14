// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"fmt"
	"reflect"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

// Errors reported by validation; their texts are translated when shown.
var (
	ErrRequired   error = i18n.NewError("form.required")
	ErrIncomplete error = i18n.NewError("form.incomplete")
	ErrInvalid    error = i18n.NewError("form.invalid")
)

// baseState is the part of [Base] the form reads, independent of the
// element's types.
type baseState struct {
	// Disabled disables the element; its value stays in the form's data.
	kit.Disableable
	id       string
	label    fmt.Stringer
	hint     fmt.Stringer
	required bool
	err      error
	touched  bool
	hidden   bool
}

// Base is what input elements share: an id, a label above, a hint or an
// error below, and validation. E is the element embedding it, so the chain
// methods return it; V is its value type.
//
//	type Color struct{ form.Base[Color, string]; … }
//	func NewColor(id string, label fmt.Stringer) *Color {
//		c := &Color{}
//		c.Init(c, id, label)
//		return c
//	}
type Base[E any, V any] struct {
	baseState
	self     *E
	validate func(V) error
}

// [Base] implements [kit.Disabler]
var _ kit.Disabler = (*Base[int, int])(nil)

// Init sets the element embedding b, its id and its label; constructors
// call it first.
func (b *Base[E, V]) Init(self *E, id string, label fmt.Stringer) {
	b.self, b.id, b.label = self, id, label
}

// ID is the key of the element's value in the form's data.
func (b *Base[E, V]) ID() string { return b.id }

// Err is the error shown below the element, or nil.
func (b *Base[E, V]) Err() error { return b.err }

// Required fails an empty value and marks the label with " *".
func (b *Base[E, V]) Required() *E { b.required = true; return b.self }

// Hint is shown below the element while it has no error.
func (b *Base[E, V]) Hint(s fmt.Stringer) *E { b.hint = s; return b.self }

// Validate checks a non-empty value after the element's own rules.
func (b *Base[E, V]) Validate(fn func(V) error) *E { b.validate = fn; return b.self }

// Disable disables or enables the element, like setting Disabled.
func (b *Base[E, V]) Disable(on bool) *E { b.Disabled = on; return b.self }

// Hide hides or shows the element: a hidden one takes no space, no focus and
// no validation, but its value stays in the form's data.
func (b *Base[E, V]) Hide(on bool) *E { b.hidden = on; return b.self }

// Elements makes the element a [Part] of its own.
func (b *Base[E, V]) Elements() []Element { return []Element{any(b.self).(Element)} }

func (b *Base[E, V]) state() *baseState { return &b.baseState }

func (b *Base[E, V]) check(v any) error {
	if x, ok := v.(V); ok && b.validate != nil {
		return b.validate(x)
	}
	return nil
}

// based is implemented by every element embedding [Base].
type based interface {
	state() *baseState
	check(v any) error
}

func hidden(e Element) bool {
	b, ok := e.(based)
	return ok && b.state().hidden
}

// canFocus reports whether e can take focus now.
func canFocus(e Element) bool { return e.Focusable() && !hidden(e) }

// IDer is implemented by elements whose value goes into the form's data.
type IDer interface {
	ID() string
}

// Checker is implemented by elements with rules of their own, such as a
// template that is only partly filled.
type Checker interface {
	Check() error
}

// Emptier reports whether an element holds no value. Without it an element
// is empty when its value is nil, zero or of length 0.
type Emptier interface {
	Empty() bool
}

func idOf(e Element) string {
	if i, ok := e.(IDer); ok {
		return i.ID()
	}
	return ""
}

func empty(e Element) bool {
	if em, ok := e.(Emptier); ok {
		return em.Empty()
	}
	v := reflect.ValueOf(e.Value())
	switch v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Slice, reflect.Map, reflect.String:
		return v.Len() == 0
	}
	return v.IsZero()
}

// validate runs the checks of an enabled element: required, its own rules,
// then Validate.
func validate(e Element) error {
	b, ok := e.(based)
	if !ok || b.state().Disabled {
		return nil
	}
	if empty(e) {
		if b.state().required {
			return ErrRequired
		}
		return nil
	}
	if ch, ok := e.(Checker); ok {
		if err := ch.Check(); err != nil {
			return err
		}
	}
	return b.check(e.Value())
}

func (b *baseState) labelText() string {
	l := str(b.label)
	if l != "" && b.required {
		l += " *"
	}
	return l
}

// hintWidth caps how wide a hint makes its element; longer hints wrap.
const hintWidth = 48

// TextWidth is the width label and hint need, the label's " *" included;
// use it in NaturalWidth.
func (b *baseState) TextWidth() int {
	return max(ansi.StringWidth(b.labelText()), min(ansi.StringWidth(str(b.hint)), hintWidth))
}

// Top is the line the body starts on, below the label; mouse handlers
// subtract it from the event's Y.
func (b *baseState) Top() int {
	if b.labelText() != "" {
		return 1
	}
	return 0
}

// bottom is the number of lines below the body.
func (b *baseState) bottom() int {
	if b.err != nil || str(b.hint) != "" {
		return 1
	}
	return 0
}

// Frame draws the label above body and the error or hint below it.
func (b *baseState) Frame(c *kit.Ctx, w int, body string) string {
	if label := labelView(c, b.labelText(), w); label != "" {
		body = lipgloss.JoinVertical(lipgloss.Left, label, body)
	}
	return b.below(c, w, body)
}

// below adds the error or hint below body.
func (b *baseState) below(c *kit.Ctx, w int, body string) string {
	st := c.Theme()
	var line string
	switch {
	case b.err != nil:
		line = st.Error.Width(w).Render(b.err.Error())
	case str(b.hint) != "":
		line = st.Muted.Italic(true).Width(w).Render(str(b.hint))
	default:
		return body
	}
	return lipgloss.JoinVertical(lipgloss.Left, body, line)
}
