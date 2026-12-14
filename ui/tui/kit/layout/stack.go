// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package layout holds container components: Stack and Router.
package layout

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
)

type Axis int

const (
	Vertical Axis = iota
	Horizontal
)

// Justify places the space items leave free along the stack axis.
type Justify int

const (
	Start Justify = iota
	Center
	End
	SpaceBetween
)

type sizeKind int

const (
	fixed sizeKind = iota
	fit
	fn
)

// Size decides an item's extent along the stack axis: a basis, optionally
// growing into free space and shrinking on overflow.
type Size struct {
	kind   sizeKind
	n      int
	fn     func(remaining, total int) int
	grow   int
	shrink bool
}

func Fixed(n int) Size     { return Size{kind: fixed, n: n} }
func Flex(weight int) Size { return Size{kind: fixed, grow: weight} }
func Fit() Size            { return Size{kind: fit} }
func Func(f func(remaining, total int) int) Size {
	return Size{kind: fn, fn: f}
}

// Grow adds a share of the free space, proportional to weight, to the basis.
func (s Size) Grow(weight int) Size { s.grow = weight; return s }

// Shrink lets the item give up cells when the bases do not fit: shrinking
// items share what is left evenly, capped at their basis unless they grow.
func (s Size) Shrink() Size { s.shrink = true; return s }

type Item struct {
	Comp kit.Component
	Size Size
}

// hidden items take no space and no gap.
func (it Item) hidden() bool { return it.Comp == nil || it.Size.hidden() }

func (s Size) hidden() bool { return s.kind == fixed && s.n <= 0 && s.grow <= 0 }

// IsZero reports whether s is the zero Size, i.e. not set.
func (s Size) IsZero() bool {
	return s.kind == fixed && s.n == 0 && s.fn == nil && s.grow == 0 && !s.shrink
}

// Stack lays out items along an axis. Bases are resolved in the order fixed
// and func, then fit (measured); free space then goes to growing items by
// weight.
type Stack struct {
	Axis  Axis
	Items []Item
	Focus int

	gap     int
	justify Justify
	focusFn func(focus int) int
}

// [Stack] implements [kit.Component]
var _ kit.Component = (*Stack)(nil)

// [Stack] implements [kit.Container]
var _ kit.Container = (*Stack)(nil)

// [Stack] implements [kit.FocusSetter]
var _ kit.FocusSetter = (*Stack)(nil)

func NewStack(axis Axis, items ...Item) *Stack {
	return &Stack{Axis: axis, Items: items}
}

// Gap is the space between visible items.
func (s *Stack) Gap(n int) *Stack { s.gap = n; return s }

// Justify places the space the items leave free (default Start).
func (s *Stack) Justify(j Justify) *Stack { s.justify = j; return s }

// FocusFn derives the focused index from Focus.
func (s *Stack) FocusFn(fn func(focus int) int) *Stack { s.focusFn = fn; return s }

func (s *Stack) Children() []kit.Component {
	cs := make([]kit.Component, 0, len(s.Items))
	for _, it := range s.Items {
		if it.Comp != nil {
			cs = append(cs, it.Comp)
		}
	}
	return cs
}

func (s *Stack) focusIndex() int {
	if s.focusFn != nil {
		return s.focusFn(s.Focus)
	}
	return s.Focus
}

func (s *Stack) FocusedChild() kit.Component {
	i := s.focusIndex()
	if i < 0 || i >= len(s.Items) {
		return nil
	}
	return s.Items[i].Comp
}

func (s *Stack) FocusChild(child kit.Component) bool {
	i := slices.IndexFunc(s.Items, func(it Item) bool { return it.Comp == child })
	if i < 0 {
		return false
	}
	s.Focus = i
	return true
}

func (s *Stack) split(w, h int) (main, cross int) {
	if s.Axis == Vertical {
		return h, w
	}
	return w, h
}

func (s *Stack) box(main, cross int) (w, h int) {
	if s.Axis == Vertical {
		return cross, main
	}
	return main, cross
}

// Sizes resolves the extent of every item for the given box.
func (s *Stack) Sizes(c *kit.Ctx, w, h int) []int {
	_, sizes := s.Layout(c, w, h)
	return sizes
}

// Layout resolves offset and extent of every item along the stack axis.
func (s *Stack) Layout(c *kit.Ctx, w, h int) (offsets, sizes []int) {
	total, cross := s.split(w, h)
	ss := make([]Size, len(s.Items))
	for i, it := range s.Items {
		if !it.hidden() {
			ss[i] = it.Size
		}
	}
	sizes = Resolve(ss, total, s.gap, func(i, remaining int) int {
		bw, bh := s.box(remaining, cross)
		measured, _ := s.split(lipgloss.Size(c.Render(s.Items[i].Comp, bw, bh)))
		return measured
	})
	return s.offsets(sizes, total), sizes
}

// Resolve gives each size its extent in total cells, gap cells apart. Bases
// are resolved in the order fixed and func, then fit, measured by measure
// with the cells left; free space then goes to growing sizes by weight.
func Resolve(sizes []Size, total, gap int, measure func(i, remaining int) int) []int {
	n := len(sizes)
	out := make([]int, n)
	shown := 0
	for _, s := range sizes {
		if !s.hidden() {
			shown++
		}
	}
	avail := max(0, total-gap*max(0, shown-1))

	bases := make([]int, n)
	remaining := avail
	for i, s := range sizes {
		if s.hidden() {
			continue
		}
		switch s.kind {
		case fixed:
			bases[i] = max(0, s.n)
		case fn:
			bases[i] = clamp(s.fn(remaining, total), remaining)
		default:
			continue
		}
		remaining = max(0, remaining-bases[i])
	}
	for i, s := range sizes {
		if s.hidden() || s.kind != fit {
			continue
		}
		bases[i] = clamp(measure(i, remaining), remaining)
		remaining -= bases[i]
	}

	needed := 0
	for _, b := range bases {
		needed += b
	}
	if needed <= avail {
		copy(out, bases)
		grow(sizes, out, avail-needed)
	} else {
		shrink(sizes, out, bases, avail)
	}
	return out
}

// grow shares free among growing sizes by weight.
func grow(sizes []Size, out []int, free int) {
	weights := 0
	for _, s := range sizes {
		if !s.hidden() {
			weights += max(0, s.grow)
		}
	}
	for i, s := range sizes {
		if s.hidden() || s.grow <= 0 || weights <= 0 {
			continue
		}
		share := free * s.grow / weights
		weights -= s.grow
		free -= share
		out[i] += share
	}
}

// shrink keeps the bases of rigid sizes in order and shares the rest evenly
// among shrinking ones; one capped below its share leaves it to others.
func shrink(sizes []Size, out, bases []int, avail int) {
	left := avail
	var flex []int
	for i, s := range sizes {
		if s.hidden() {
			continue
		}
		if s.shrink {
			flex = append(flex, i)
			continue
		}
		out[i] = clamp(bases[i], left)
		left -= out[i]
	}
	for {
		j := slices.IndexFunc(flex, func(i int) bool {
			return sizes[i].grow <= 0 && bases[i]*len(flex) < left
		})
		if j < 0 {
			break
		}
		i := flex[j]
		out[i] = bases[i]
		left -= bases[i]
		flex = slices.Delete(flex, j, j+1)
	}
	for j, i := range flex {
		share := left / (len(flex) - j)
		left -= share
		out[i] = share
	}
}

// offsets places the sized items, spreading free space per Justify.
func (s *Stack) offsets(sizes []int, total int) []int {
	used, visible := 0, 0
	for _, size := range sizes {
		if size > 0 {
			used += size
			visible++
		}
	}
	used += s.gap * max(0, visible-1)
	free := max(0, total-used)

	offsets := make([]int, len(sizes))
	x := 0
	switch s.justify {
	case Center:
		x = free / 2
	case End:
		x = free
	}
	seen := 0
	for i, size := range sizes {
		offsets[i] = x
		if size <= 0 {
			continue
		}
		seen++
		x += size + s.gap
		if s.justify == SpaceBetween && seen < visible {
			extra := free / (visible - seen)
			free -= extra
			x += extra
		}
	}
	return offsets
}

func clamp(v, hi int) int { return max(0, min(v, hi)) }

func (s *Stack) Render(c *kit.Ctx, w, h int) string {
	offsets, sizes := s.Layout(c, w, h)
	_, cross := s.split(w, h)

	parts := make([]string, 0, len(s.Items))
	cursor := 0
	for i, it := range s.Items {
		size := sizes[i]
		if size <= 0 || it.Comp == nil {
			continue
		}
		if pad := offsets[i] - cursor; pad > 0 {
			parts = append(parts, s.spacer(pad))
		}
		bw, bh := s.box(size, cross)
		x, y := s.box(offsets[i], 0)
		view := c.RenderAt(it.Comp, x, y, bw, bh)
		parts = append(parts, lipgloss.NewStyle().Width(bw).Height(bh).MaxWidth(bw).MaxHeight(bh).Render(view))
		cursor = offsets[i] + size
	}

	if s.Axis == Vertical {
		return lipgloss.JoinVertical(lipgloss.Left, parts...)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (s *Stack) spacer(n int) string {
	if s.Axis == Vertical {
		return strings.Repeat("\n", n-1)
	}
	return strings.Repeat(" ", n)
}
