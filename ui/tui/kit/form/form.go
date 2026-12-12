// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package form is a form container for the kit. Its elements are components;
// their values map onto a struct with "form" tags or a string keyed map.
package form

import (
	"fmt"
	"reflect"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/ui/tui/kit"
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
// share of the row.
type Sizer interface {
	NaturalWidth() int
}

type Align int

const (
	Stretch Align = iota
	Left
	Center
	Right
	SpaceBetween
)

type Field struct {
	ID   string
	Elem Element
	// Group starts a group that a wrapping row keeps on one line if it can.
	Group bool
}

type Row struct {
	Fields []Field
	Align  *Align
	// Wrap continues fields on further lines when they do not fit.
	Wrap bool
}

// Item is a row with a single field.
func Item(id string, elem Element) Row { return Row{[]Field{{id, elem, false}}, nil, false} }

// Line is a row with several fields side by side.
func Line(fields ...Field) Row { return Row{fields, nil, false} }

// F names an element for [Line].
func F(id string, elem Element) Field { return Field{id, elem, false} }

// Grouped marks f as the start of a group (see [Row.Wrapping]).
func (f Field) Grouped() Field { f.Group = true; return f }

// Aligned overrides the form's default alignment for this row.
func (r Row) Aligned(a Align) Row { r.Align = &a; return r }

// Wrapping lets the row continue on further lines when it is too narrow.
func (r Row) Wrapping() Row { r.Wrap = true; return r }

// Form holds rows of elements. T models the data (see package doc).
type Form[T any] struct {
	// WindowTitle is shown as window title, e.g. when the form is a popup.
	WindowTitle fmt.Stringer
	// OnSubmit receives the data, or the error mapping it failed with.
	OnSubmit func(c *kit.Ctx, data T, err error) tea.Cmd
	// OnCancel runs on cancel; without it cancel does nothing.
	OnCancel func(c *kit.Ctx) tea.Cmd
	// OnReset runs after the elements were reset.
	OnReset func(c *kit.Ctx) tea.Cmd
	// DiscardGuard, when set, is asked before cancel or reset throw away
	// changes; it calls discard to go ahead.
	DiscardGuard func(c *kit.Ctx, discard func() tea.Cmd) tea.Cmd
	// OnChange runs after an element changed its value through input.
	OnChange func(c *kit.Ctx) tea.Cmd
	// OnEdge, when set, runs instead of wrapping when focus would move past
	// the first (Prev) or last (Next) element.
	OnEdge func(c *kit.Ctx, a Action) tea.Cmd
	// ResetToInitial restores the initial data on reset instead of zeroing.
	ResetToInitial bool
	Align          Align
	// Compact sizes the form to its content instead of the granted width.
	Compact bool
	// Disabled disables every element; their values stay in Get.
	kit.Disableable

	initial T
	rows    []Row
	fields  []Field
	active  int
	offset  int
}

func New[T any](rows ...Row) *Form[T] {
	f := &Form[T]{ResetToInitial: true, rows: rows}
	for _, r := range rows {
		f.fields = append(f.fields, r.Fields...)
	}
	f.active = -1
	f.step(1)
	f.initial, _ = f.Get()
	return f
}

// Initial returns the data the form compares against for unsaved changes.
func (f *Form[T]) Initial() T { return f.initial }

// SetInitial fills the elements and remembers the result as unchanged state.
func (f *Form[T]) SetInitial(data T) {
	_ = f.Set(data)
	if normalized, err := f.Get(); err == nil {
		data = normalized
	}
	f.initial = data
}

func (f *Form[T]) Get() (T, error) {
	var data T
	err := mapTo(f.values(), &data)
	return data, err
}

// Set fills the elements from data. A struct sets every tagged field, a map
// only the keys it has.
func (f *Form[T]) Set(data T) error {
	values, err := mapFrom(data)
	if err != nil {
		return err
	}
	f.setValues(values)
	return nil
}

// Changed reports whether the data differs from the initial data. A mapping
// error counts as changed.
func (f *Form[T]) Changed() bool {
	data, err := f.Get()
	return err != nil || !reflect.DeepEqual(data, f.initial)
}

// Elem returns the element with the given id, or nil.
func (f *Form[T]) Elem(id string) Element {
	for _, fd := range f.fields {
		if fd.ID == id {
			return fd.Elem
		}
	}
	return nil
}

// FocusID focuses the element with the given id if it can take focus.
func (f *Form[T]) FocusID(id string) {
	for i, fd := range f.fields {
		if fd.ID == id && fd.Elem.Focusable() {
			f.active = i
		}
	}
}

func (f *Form[T]) values() map[string]any {
	values := make(map[string]any, len(f.fields))
	for _, fd := range f.fields {
		values[fd.ID] = fd.Elem.Value()
	}
	return values
}

func (f *Form[T]) setValues(values map[string]any) {
	for _, fd := range f.fields {
		if v, ok := values[fd.ID]; ok {
			fd.Elem.SetValue(v)
		}
	}
}

// FocusFirst focuses the first focusable element.
func (f *Form[T]) FocusFirst() { f.active = -1; f.step(1) }

// FocusLast focuses the last focusable element.
func (f *Form[T]) FocusLast() { f.active = len(f.fields); f.step(-1) }

// move steps focus in direction d; past the ends it wraps or calls OnEdge.
func (f *Form[T]) move(c *kit.Ctx, d int) tea.Cmd {
	if f.OnEdge != nil {
		i := f.active + d
		for i >= 0 && i < len(f.fields) && !f.fields[i].Elem.Focusable() {
			i += d
		}
		if i < 0 || i >= len(f.fields) {
			if d > 0 {
				return f.OnEdge(c, Next)
			}
			return f.OnEdge(c, Prev)
		}
	}
	f.step(d)
	return nil
}

// step moves focus to the next focusable element in direction d, wrapping.
func (f *Form[T]) step(d int) {
	n := len(f.fields)
	for i := 1; i <= n; i++ {
		idx := ((f.active+d*i)%n + n) % n
		if f.fields[idx].Elem.Focusable() {
			f.active = idx
			return
		}
	}
}

func (f *Form[T]) Submit(c *kit.Ctx) tea.Cmd {
	if f.OnSubmit == nil {
		return nil
	}
	data, err := f.Get()
	return f.OnSubmit(c, data, err)
}

// Cancel runs OnCancel, asking the DiscardGuard first if data changed.
func (f *Form[T]) Cancel(c *kit.Ctx) tea.Cmd {
	if f.OnCancel == nil {
		return nil
	}
	return f.guard(c, func() tea.Cmd { return f.OnCancel(c) })
}

// Reset resets all elements, asking the DiscardGuard first if data changed.
func (f *Form[T]) Reset(c *kit.Ctx) tea.Cmd {
	return f.guard(c, func() tea.Cmd {
		for _, fd := range f.fields {
			fd.Elem.Reset()
		}
		if f.ResetToInitial {
			_ = f.Set(f.initial)
		}
		f.active = -1
		f.step(1)
		if f.OnReset != nil {
			return f.OnReset(c)
		}
		return nil
	})
}

func (f *Form[T]) guard(c *kit.Ctx, discard func() tea.Cmd) tea.Cmd {
	if f.DiscardGuard == nil || !f.Changed() {
		return discard()
	}
	return f.DiscardGuard(c, discard)
}

// Action is something an element asks its form to do.
type Action int

const (
	Next Action = iota
	Prev
	Submit
	Cancel
	Reset
)

type actor interface {
	act(c *kit.Ctx, a Action) tea.Cmd
	setValues(values map[string]any)
	changed(c *kit.Ctx) tea.Cmd
}

func (f *Form[T]) changed(c *kit.Ctx) tea.Cmd {
	if f.OnChange == nil {
		return nil
	}
	return f.OnChange(c)
}

// Changed tells the form c belongs to that an element changed its value.
// Elements call it after input; it runs [Form.OnChange].
func Changed(c *kit.Ctx) tea.Cmd {
	if f, ok := kit.Nearest[actor](c); ok {
		return f.changed(c)
	}
	return nil
}

func (f *Form[T]) act(c *kit.Ctx, a Action) tea.Cmd {
	switch a {
	case Next:
		return f.move(c, 1)
	case Prev:
		return f.move(c, -1)
	case Submit:
		return f.Submit(c)
	case Cancel:
		return f.Cancel(c)
	case Reset:
		return f.Reset(c)
	}
	return nil
}

// Act runs a on the form c belongs to (the nearest one).
func Act(c *kit.Ctx, a Action) tea.Cmd {
	if f, ok := kit.Nearest[actor](c); ok {
		return f.act(c, a)
	}
	return nil
}

// Do returns a press handler for a, e.g. for a [Button].
func Do(a Action) func(c *kit.Ctx) tea.Cmd {
	return func(c *kit.Ctx) tea.Cmd { return Act(c, a) }
}

// SetValues sets elements of the form c belongs to by id, e.g. after an
// import popup. Unknown ids are ignored.
func SetValues(c *kit.Ctx, values map[string]any) {
	if f, ok := kit.Nearest[actor](c); ok {
		f.setValues(values)
	}
}

func (f *Form[T]) Title() string {
	if f.WindowTitle == nil {
		return ""
	}
	return f.WindowTitle.String()
}
