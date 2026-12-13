// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package form is a composite widget: a form container whose elements are
// components; their values map onto a struct with "form" tags or a string
// keyed map.
package form

import (
	"fmt"
	"reflect"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

// Form holds rows of elements. T models the data (see package doc).
// Configure it with the chain methods below.
type Form[T any] struct {
	// Disabled disables every element; their values stay in Get.
	kit.Disableable

	windowTitle    fmt.Stringer
	onSubmit       func(c *kit.Ctx, data T, err error) tea.Cmd
	onCancel       func(c *kit.Ctx) tea.Cmd
	onReset        func(c *kit.Ctx) tea.Cmd
	discardGuard   func(c *kit.Ctx, discard func() tea.Cmd) tea.Cmd
	onChange       func(c *kit.Ctx) tea.Cmd
	onEdge         func(c *kit.Ctx, a Action) tea.Cmd
	resetToInitial bool
	align          Align
	compact        bool
	scrolling      widget.Scroll

	initial T
	rows    []*row
	elems   []Element
	active  int
	offset  int
}

// [Form] implements [kit.Component]
var _ kit.Component = (*Form[any])(nil)

// [Form] implements [kit.Container]
var _ kit.Container = (*Form[any])(nil)

// [Form] implements [kit.FocusSetter]
var _ kit.FocusSetter = (*Form[any])(nil)

// [Form] implements [kit.Keyed]
var _ kit.Keyed = (*Form[any])(nil)

// [Form] implements [kit.MouseHandler]
var _ kit.MouseHandler = (*Form[any])(nil)

// [Form] implements [kit.Titled]
var _ kit.Titled = (*Form[any])(nil)

// [Form] implements [kit.Guarded]
var _ kit.Guarded = (*Form[any])(nil)

// [Form] implements [kit.Disabler]
var _ kit.Disabler = (*Form[any])(nil)

// [Form] implements [Sizer]
var _ Sizer = (*Form[any])(nil)

// New builds a form from its rows, top to bottom.
func New[T any](parts ...Part) *Form[T] {
	f := &Form[T]{resetToInitial: true}
	for _, p := range parts {
		r := toRow(p)
		f.rows = append(f.rows, r)
		f.elems = append(f.elems, r.elems...)
	}
	f.FocusFirst()
	f.initial, _ = f.Get()
	return f
}

// Initial returns the data the form compares against for unsaved changes.
func (f *Form[T]) Initial() T { return f.initial }

// SetInitial fills the elements and remembers the result as unchanged state.
func (f *Form[T]) SetInitial(data T) *Form[T] {
	_ = f.Set(data)
	if normalized, err := f.Get(); err == nil {
		data = normalized
	}
	f.initial = data
	return f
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

// Unsaved reports changes a [Form.DiscardGuard] protects; forms without a
// guard (e.g. a search bar) never count as unsaved.
func (f *Form[T]) Unsaved() bool { return f.discardGuard != nil && f.Changed() }

// Elem returns the element with the given id, or nil.
func (f *Form[T]) Elem(id string) Element {
	if i := f.index(id); i >= 0 {
		return f.elems[i]
	}
	return nil
}

// index is the position of the element with the given id in elems, or -1.
func (f *Form[T]) index(id string) int {
	if id == "" {
		return -1
	}
	return slices.IndexFunc(f.elems, func(e Element) bool { return idOf(e) == id })
}

func (f *Form[T]) values() map[string]any {
	values := make(map[string]any, len(f.elems))
	for _, e := range f.elems {
		if id := idOf(e); id != "" {
			values[id] = e.Value()
		}
	}
	return values
}

func (f *Form[T]) setValues(values map[string]any) {
	for _, e := range f.elems {
		if id := idOf(e); id != "" {
			if v, ok := values[id]; ok {
				e.SetValue(v)
			}
		}
	}
}

func (f *Form[T]) Title() string { return str(f.windowTitle) }

// WindowTitle is shown as window title, e.g. when the form is a popup.
func (f *Form[T]) WindowTitle(s fmt.Stringer) *Form[T] { f.windowTitle = s; return f }

// OnSubmit receives the data, or the error mapping it failed with. It runs
// only when every element is valid.
func (f *Form[T]) OnSubmit(fn func(c *kit.Ctx, data T, err error) tea.Cmd) *Form[T] {
	f.onSubmit = fn
	return f
}

// OnCancel runs on cancel; without it cancel does nothing.
func (f *Form[T]) OnCancel(fn func(c *kit.Ctx) tea.Cmd) *Form[T] { f.onCancel = fn; return f }

// OnReset runs after the elements were reset.
func (f *Form[T]) OnReset(fn func(c *kit.Ctx) tea.Cmd) *Form[T] { f.onReset = fn; return f }

// DiscardGuard is asked before cancel or reset throw away changes; it calls
// discard to go ahead.
func (f *Form[T]) DiscardGuard(fn func(c *kit.Ctx, discard func() tea.Cmd) tea.Cmd) *Form[T] {
	f.discardGuard = fn
	return f
}

// OnChange runs after an element changed its value through input.
func (f *Form[T]) OnChange(fn func(c *kit.Ctx) tea.Cmd) *Form[T] { f.onChange = fn; return f }

// OnEdge runs instead of wrapping when focus would move past the first
// (Prev) or last (Next) element.
func (f *Form[T]) OnEdge(fn func(c *kit.Ctx, a Action) tea.Cmd) *Form[T] { f.onEdge = fn; return f }

// ResetToInitial restores the initial data on reset (default) instead of
// zeroing the elements.
func (f *Form[T]) ResetToInitial(on bool) *Form[T] { f.resetToInitial = on; return f }

// Align is the alignment of rows that set none (default Stretch).
func (f *Form[T]) Align(a Align) *Form[T] { f.align = a; return f }

// Scroll sets where the focused row stays when not all rows fit (default
// [widget.ScrollEdge]).
func (f *Form[T]) Scroll(s widget.Scroll) *Form[T] { f.scrolling = s; return f }

// Compact sizes the form to its content instead of the granted width, as
// popups need.
func (f *Form[T]) Compact() *Form[T] { f.compact = true; return f }
