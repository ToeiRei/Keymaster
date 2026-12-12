// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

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

// Submit validates the elements and runs OnSubmit with the data. When an
// element is invalid it shows the errors and focuses the first one instead.
func (f *Form[T]) Submit(c *kit.Ctx) tea.Cmd {
	if !f.Validate() {
		f.focusInvalid()
		return nil
	}
	if f.onSubmit == nil {
		return nil
	}
	data, err := f.Get()
	return f.onSubmit(c, data, err)
}

// Cancel runs OnCancel, asking the DiscardGuard first if data changed.
func (f *Form[T]) Cancel(c *kit.Ctx) tea.Cmd {
	if f.onCancel == nil {
		return nil
	}
	return f.guard(c, func() tea.Cmd { return f.onCancel(c) })
}

// Reset resets all elements, asking the DiscardGuard first if data changed.
func (f *Form[T]) Reset(c *kit.Ctx) tea.Cmd {
	return f.guard(c, func() tea.Cmd {
		for _, e := range f.elems {
			e.Reset()
		}
		if f.resetToInitial {
			_ = f.Set(f.initial)
		}
		f.clearErrors()
		f.FocusFirst()
		if f.onReset != nil {
			return f.onReset(c)
		}
		return nil
	})
}

func (f *Form[T]) guard(c *kit.Ctx, discard func() tea.Cmd) tea.Cmd {
	if f.discardGuard == nil || !f.Changed() {
		return discard()
	}
	return f.discardGuard(c, discard)
}

func (f *Form[T]) changed(c *kit.Ctx) tea.Cmd {
	f.edited()
	if f.onChange == nil {
		return nil
	}
	return f.onChange(c)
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

// Changed tells the form c belongs to that an element changed its value.
// Elements call it after input; it runs [Form.OnChange].
func Changed(c *kit.Ctx) tea.Cmd {
	if f, ok := kit.Nearest[actor](c); ok {
		return f.changed(c)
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
