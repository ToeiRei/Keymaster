// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package layout holds container components: Stack and Router.
package layout

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/ui/tui/kit"
)

type Axis int

const (
	Vertical Axis = iota
	Horizontal
)

type sizeKind int

const (
	fixed sizeKind = iota
	flex
	fit
	fn
)

// Size decides an item's extent along the stack axis.
type Size struct {
	kind sizeKind
	n    int
	fn   func(remaining, total int) int
}

func Fixed(n int) Size     { return Size{kind: fixed, n: n} }
func Flex(weight int) Size { return Size{kind: flex, n: weight} }
func Fit() Size            { return Size{kind: fit} }
func Func(f func(remaining, total int) int) Size {
	return Size{kind: fn, fn: f}
}

type Item struct {
	Comp kit.Component
	Size Size
}

// Stack lays out items along an axis. Sizes are resolved in the order fixed
// and func, then fit (measured), then flex (by weight).
type Stack struct {
	Axis  Axis
	Gap   int
	Items []Item
	Focus int
	// FocusFn, when set, derives the focused index instead of Focus.
	FocusFn func() int
}

func NewStack(axis Axis, items ...Item) *Stack {
	return &Stack{Axis: axis, Items: items}
}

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
	if s.FocusFn != nil {
		return s.FocusFn()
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
	if s.FocusFn != nil {
		return false
	}
	for i, it := range s.Items {
		if it.Comp == child {
			s.Focus = i
			return true
		}
	}
	return false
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

// Sizes resolves the extent of every item for the given main size.
func (s *Stack) Sizes(c *kit.Ctx, w, h int) []int {
	total, cross := s.split(w, h)
	sizes := make([]int, len(s.Items))
	remaining := max(0, total-s.Gap*max(0, len(s.Items)-1))

	for i, it := range s.Items {
		switch it.Size.kind {
		case fixed:
			sizes[i] = clamp(it.Size.n, remaining)
		case fn:
			sizes[i] = clamp(it.Size.fn(remaining, total), remaining)
		default:
			continue
		}
		remaining -= sizes[i]
	}
	for i, it := range s.Items {
		if it.Size.kind != fit || it.Comp == nil {
			continue
		}
		bw, bh := s.box(remaining, cross)
		mw, mh := lipgloss.Size(c.Render(it.Comp, bw, bh))
		measured := mh
		if s.Axis == Horizontal {
			measured = mw
		}
		sizes[i] = clamp(measured, remaining)
		remaining -= sizes[i]
	}
	weights := 0
	for _, it := range s.Items {
		if it.Size.kind == flex {
			weights += it.Size.n
		}
	}
	for i, it := range s.Items {
		if it.Size.kind != flex || weights <= 0 {
			continue
		}
		sizes[i] = remaining * it.Size.n / weights
		weights -= it.Size.n
		remaining -= sizes[i]
	}
	return sizes
}

func clamp(v, hi int) int { return max(0, min(v, hi)) }

func (s *Stack) Render(c *kit.Ctx, w, h int) string {
	sizes := s.Sizes(c, w, h)
	_, cross := s.split(w, h)

	parts := make([]string, 0, len(s.Items))
	offset := 0
	for i, it := range s.Items {
		size := sizes[i]
		if size <= 0 || it.Comp == nil {
			continue
		}
		if len(parts) > 0 {
			offset += s.Gap
		}
		bw, bh := s.box(size, cross)
		x, y := offset, 0
		if s.Axis == Vertical {
			x, y = 0, offset
		}
		view := c.RenderAt(it.Comp, x, y, bw, bh)
		parts = append(parts, lipgloss.NewStyle().Width(bw).Height(bh).MaxWidth(bw).MaxHeight(bh).Render(view))
		offset += size
	}

	if s.Axis == Vertical {
		return joinWithGap(parts, s.Gap, func(p []string) string { return lipgloss.JoinVertical(lipgloss.Left, p...) }, strings.Repeat("\n", max(0, s.Gap-1)))
	}
	return joinWithGap(parts, s.Gap, func(p []string) string { return lipgloss.JoinHorizontal(lipgloss.Top, p...) }, strings.Repeat(" ", s.Gap))
}

func joinWithGap(parts []string, gap int, join func([]string) string, spacer string) string {
	if gap <= 0 || len(parts) < 2 {
		return join(parts)
	}
	spaced := make([]string, 0, len(parts)*2-1)
	for i, p := range parts {
		if i > 0 {
			spaced = append(spaced, spacer)
		}
		spaced = append(spaced, p)
	}
	return join(spaced)
}
