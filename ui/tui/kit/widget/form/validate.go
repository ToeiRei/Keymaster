// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

// Validate checks every element, shows the errors below them and reports
// whether all passed. Submit calls it first.
func (f *Form[T]) Validate() bool {
	ok := true
	for _, e := range f.elems {
		if !f.check(e) {
			ok = false
		}
	}
	return ok
}

// SetError shows err below the element with the given id, e.g. one the
// server reported after submit; nil clears it. Its next change checks it
// again.
func (f *Form[T]) SetError(id string, err error) {
	if b, ok := f.Elem(id).(based); ok {
		b.state().err = err
	}
}

func (f *Form[T]) check(e Element) bool {
	b, ok := e.(based)
	if !ok {
		return true
	}
	if b.state().hidden {
		b.state().err = nil
		return true
	}
	b.state().err = validate(e)
	return b.state().err == nil
}

// focusInvalid focuses the first element showing an error.
func (f *Form[T]) focusInvalid() {
	for i, e := range f.elems {
		if b, ok := e.(based); ok && b.state().err != nil && canFocus(e) {
			f.active = i
			return
		}
	}
}

// edited marks the active element as changed by input; one showing an error
// is checked again right away.
func (f *Form[T]) edited() {
	e := f.current()
	if b, ok := e.(based); ok {
		b.state().touched = true
		if b.state().err != nil {
			f.check(e)
		}
	}
}

// left checks the element at i after focus left it, if input changed it.
func (f *Form[T]) left(i int) {
	if i == f.active || i < 0 || i >= len(f.elems) {
		return
	}
	if b, ok := f.elems[i].(based); ok && b.state().touched {
		f.check(f.elems[i])
	}
}

func (f *Form[T]) clearErrors() {
	for _, e := range f.elems {
		if b, ok := e.(based); ok {
			b.state().err, b.state().touched = nil, false
		}
	}
}
