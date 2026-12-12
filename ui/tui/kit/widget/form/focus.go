// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
)

func (f *Form[T]) Children() []kit.Component {
	cs := make([]kit.Component, len(f.elems))
	for i, e := range f.elems {
		cs[i] = e
	}
	return cs
}

func (f *Form[T]) FocusedChild() kit.Component { return f.current() }

func (f *Form[T]) FocusChild(child kit.Component) bool {
	i := slices.IndexFunc(f.elems, func(e Element) bool { return kit.Component(e) == child })
	if i < 0 || !f.elems[i].Focusable() {
		return false
	}
	f.focus(i)
	return true
}

func (f *Form[T]) Bindings(c *kit.Ctx) []kit.Binding {
	bs := []kit.Binding{
		{Key: keys.Next(), Do: func(c *kit.Ctx) tea.Cmd { return f.move(c, 1) }},
		{Key: keys.Prev(), Do: func(c *kit.Ctx) tea.Cmd { return f.move(c, -1) }},
	}
	for _, e := range f.elems {
		if g, ok := e.(Global); ok {
			bs = append(bs, g.GlobalBindings()...)
		}
	}
	return bs
}

// HandleMouse moves focus with the wheel like tab and shift+tab, but stops
// at the ends, so an outer view can scroll on.
func (f *Form[T]) HandleMouse(c *kit.Ctx, ev kit.MouseEvent) (bool, tea.Cmd) {
	if ev.Kind != kit.MouseWheel {
		return false, nil
	}
	d := 1
	if ev.Button == tea.MouseWheelUp {
		d = -1
	}
	if f.atEdge(d) {
		return false, nil
	}
	f.focus(f.step(f.active, d))
	return true, nil
}

// FocusFirst focuses the first focusable element.
func (f *Form[T]) FocusFirst() { f.active = f.step(-1, 1) }

// FocusLast focuses the last focusable element.
func (f *Form[T]) FocusLast() { f.active = f.step(len(f.elems), -1) }

// FocusID focuses the element with the given id if it can take focus.
func (f *Form[T]) FocusID(id string) {
	if i := f.index(id); i >= 0 && f.elems[i].Focusable() {
		f.active = i
	}
}

// current is the focused element, or nil.
func (f *Form[T]) current() Element {
	if f.active < 0 || f.active >= len(f.elems) {
		return nil
	}
	return f.elems[f.active]
}

// focus moves focus to i and validates the element it left.
func (f *Form[T]) focus(i int) {
	prev := f.active
	f.active = i
	f.left(prev)
}

// move steps focus in direction d; past the ends it wraps or calls OnEdge.
func (f *Form[T]) move(c *kit.Ctx, d int) tea.Cmd {
	if f.onEdge != nil && f.atEdge(d) {
		if d > 0 {
			return f.onEdge(c, Next)
		}
		return f.onEdge(c, Prev)
	}
	f.focus(f.step(f.active, d))
	return nil
}

// atEdge reports whether no focusable element follows in direction d.
func (f *Form[T]) atEdge(d int) bool {
	for i := f.active + d; i >= 0 && i < len(f.elems); i += d {
		if f.elems[i].Focusable() {
			return false
		}
	}
	return true
}

// step is the next focusable element after from in direction d, wrapping,
// or from when there is none.
func (f *Form[T]) step(from, d int) int {
	n := len(f.elems)
	for i := 1; i <= n; i++ {
		if idx := ((from+d*i)%n + n) % n; f.elems[idx].Focusable() {
			return idx
		}
	}
	return from
}
