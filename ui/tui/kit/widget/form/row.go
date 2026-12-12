// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

type Align int

const (
	Stretch Align = iota
	Left
	Center
	Right
	SpaceBetween
)

// Part is one row of a form: an element, which is a row of its own, or
// several elements side by side from [Row].
type Part interface {
	Elements() []Element
}

// row is a line of elements built by [Row].
type row struct {
	elems []Element
	// group marks elements that start a group (see [row.Group]).
	group []bool
	align *Align
	wrap  bool
}

// Row places elements side by side.
func Row(elems ...Element) *row {
	return &row{elems, make([]bool, len(elems)), nil, false}
}

func (r *row) Elements() []Element { return r.elems }

// Group appends elements as a group, which a wrapping row moves to a new
// line together.
func (r *row) Group(elems ...Element) *row {
	for i, e := range elems {
		r.elems = append(r.elems, e)
		r.group = append(r.group, i == 0)
	}
	return r
}

// Wrapping lets the row continue on further lines when it is too narrow.
func (r *row) Wrapping() *row { r.wrap = true; return r }

// Align overrides the form's alignment for this row; Stretch, Left, Center,
// Right and SpaceBetween are short for it.
func (r *row) Align(a Align) *row { r.align = &a; return r }

func (r *row) Stretch() *row      { return r.Align(Stretch) }
func (r *row) Left() *row         { return r.Align(Left) }
func (r *row) Center() *row       { return r.Align(Center) }
func (r *row) Right() *row        { return r.Align(Right) }
func (r *row) SpaceBetween() *row { return r.Align(SpaceBetween) }

// toRow turns a part into a row.
func toRow(p Part) *row {
	if r, ok := p.(*row); ok {
		return r
	}
	return Row(p.Elements()...)
}
