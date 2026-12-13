// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

const (
	gap          = 1
	defaultWidth = 20
)

func natural(e Element, fallback int) int {
	if s, ok := e.(Sizer); ok {
		return s.NaturalWidth()
	}
	return fallback
}

// NaturalWidth is the width of the widest row at natural element widths.
func (f *Form[T]) NaturalWidth() int {
	width := 0
	for _, r := range f.rows {
		width = max(width, span(r.visible().elems))
	}
	return width
}

func (f *Form[T]) rowAlign(r *row) Align {
	if r.align != nil {
		return *r.align
	}
	return f.align
}

// layoutRow returns x offset and width per field. Fields with a natural
// width of 0 are hidden.
func (f *Form[T]) layoutRow(c *kit.Ctx, r *row, w int) (xs, ws []int) {
	align := f.rowAlign(r)
	s := layout.NewStack(layout.Horizontal).Gap(gap).Justify(justify[align])
	for _, e := range r.elems {
		size := layout.Flex(1).Shrink()
		if sz, ok := e.(Sizer); ok {
			nat := sz.NaturalWidth()
			size = layout.Fixed(nat).Shrink()
			if align == Stretch && nat > 0 {
				size = size.Grow(1)
			}
		}
		s.Items = append(s.Items, layout.Item{Comp: e, Size: size})
	}
	return s.Layout(c, w, 1)
}

var justify = map[Align]layout.Justify{
	Stretch:      layout.Start,
	Left:         layout.Start,
	Center:       layout.Center,
	Right:        layout.End,
	SpaceBetween: layout.SpaceBetween,
}

// lines splits wrapping rows that do not fit into w into several rows,
// leaving hidden elements out.
func (f *Form[T]) lines(w int) []*row {
	rows := make([]*row, 0, len(f.rows))
	for _, r := range f.rows {
		r = r.visible()
		switch {
		case len(r.elems) == 0:
		case r.wrap:
			rows = append(rows, r.wrapped(w)...)
		default:
			rows = append(rows, r)
		}
	}
	return rows
}

// visible is r without its hidden elements.
func (r *row) visible() *row {
	if !slices.ContainsFunc(r.elems, hidden) {
		return r
	}
	v := &row{align: r.align, wrap: r.wrap}
	for i, e := range r.elems {
		if !hidden(e) {
			v.elems = append(v.elems, e)
			v.group = append(v.group, r.group[i])
		}
	}
	return v
}

// wrapped splits r into lines that fit into w, moving a group to a new line
// as a whole.
func (r *row) wrapped(w int) []*row {
	var lines []*row
	line := &row{align: r.align}
	for i, e := range r.elems {
		need := natural(e, defaultWidth)
		if r.group[i] {
			need = span(r.elems[i:r.groupEnd(i)])
		}
		if len(line.elems) > 0 && need > 0 && span(line.elems)+gap+need > w {
			lines = append(lines, line)
			line = &row{align: r.align}
		}
		line.elems = append(line.elems, e)
	}
	return append(lines, line)
}

// groupEnd is the index after the group starting at i.
func (r *row) groupEnd(i int) int {
	end := i + 1
	for end < len(r.elems) && !r.group[end] {
		end++
	}
	return end
}

// span is the width of elems side by side; hidden ones take no gap.
func span(elems []Element) int {
	width := -gap
	for _, e := range elems {
		if n := natural(e, defaultWidth); n > 0 {
			width += n + gap
		}
	}
	return max(0, width)
}

// placed is a row laid out: x offset and width per element, its first line
// and its height.
type placed struct {
	*row
	xs, ws      []int
	top, height int
}

func (f *Form[T]) Render(c *kit.Ctx, w, h int) string {
	if f.compact {
		w = min(w, f.NaturalWidth())
	}
	rows, total := f.measure(c, w, h)
	f.scroll(rows, total, h)
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		y := r.top - f.offset
		if r.height == 0 || y < 0 || y >= h {
			continue
		}
		lines = append(lines, drawRow(c, r, y, min(r.height, h-y)))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// measure lays out the lines at width w; a row is as tall as its tallest
// element.
func (f *Form[T]) measure(c *kit.Ctx, w, h int) (rows []placed, total int) {
	for _, r := range f.lines(w) {
		p := placed{row: r, top: total}
		p.xs, p.ws = f.layoutRow(c, r, w)
		for i, e := range r.elems {
			if view := c.Render(e, p.ws[i], max(h, 1)); view != "" {
				p.height = max(p.height, lipgloss.Height(view))
			}
		}
		rows = append(rows, p)
		total += p.height
	}
	return rows, total
}

// scroll moves offset so the active row shows as the scroll mode asks.
func (f *Form[T]) scroll(rows []placed, total, h int) {
	top, height := 0, 0
	if len(rows) > 0 {
		active := f.current()
		i := slices.IndexFunc(rows, func(r placed) bool { return slices.Contains(r.elems, active) })
		top, height = rows[max(0, i)].top, rows[max(0, i)].height
	}
	f.offset = f.scrolling.Offset(f.offset, top, height, h, total)
}

// drawRow draws r at line y, cut to height h.
func drawRow(c *kit.Ctx, r placed, y, h int) string {
	var parts []string
	cursor := 0
	for i, e := range r.elems {
		x, w := r.xs[i], r.ws[i]
		if pad := x - cursor; pad > 0 {
			parts = append(parts, strings.Repeat(" ", pad))
		}
		parts = append(parts, lipgloss.NewStyle().Width(w).Render(c.RenderAt(e, x, y, w, h)))
		cursor = x + w
	}
	return lipgloss.NewStyle().MaxHeight(h).Render(lipgloss.JoinHorizontal(lipgloss.Top, parts...))
}
