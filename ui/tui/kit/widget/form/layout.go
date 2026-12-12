// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package form

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
)

const (
	gap          = 1
	defaultWidth = 20
)

func (f *Form[T]) Children() []kit.Component {
	cs := make([]kit.Component, len(f.fields))
	for i, fd := range f.fields {
		cs[i] = fd.Elem
	}
	return cs
}

func (f *Form[T]) FocusedChild() kit.Component {
	if f.active < 0 || f.active >= len(f.fields) {
		return nil
	}
	return f.fields[f.active].Elem
}

func (f *Form[T]) FocusChild(child kit.Component) bool {
	for i, fd := range f.fields {
		if kit.Component(fd.Elem) == child && fd.Elem.Focusable() {
			f.active = i
			return true
		}
	}
	return false
}

func (f *Form[T]) Bindings(c *kit.Ctx) []kit.Binding {
	bs := []kit.Binding{
		{Key: keys.Next(), Do: func(c *kit.Ctx) tea.Cmd { return f.move(c, 1) }},
		{Key: keys.Prev(), Do: func(c *kit.Ctx) tea.Cmd { return f.move(c, -1) }},
	}
	for _, fd := range f.fields {
		if g, ok := fd.Elem.(Global); ok {
			bs = append(bs, g.GlobalBindings()...)
		}
	}
	return bs
}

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
		rw := gap * max(0, len(r.Fields)-1)
		for _, fd := range r.Fields {
			rw += natural(fd.Elem, defaultWidth)
		}
		width = max(width, rw)
	}
	return width
}

func (f *Form[T]) align(r Row) Align {
	if r.Align != nil {
		return *r.Align
	}
	return f.Align
}

// layoutRow returns x offset and width per field. Fields with a natural
// width of 0 are hidden.
func (f *Form[T]) layoutRow(c *kit.Ctx, r Row, w int) (xs, ws []int) {
	align := f.align(r)
	s := layout.Stack{Axis: layout.Horizontal, Gap: gap, Justify: justify[align]}
	for _, fd := range r.Fields {
		size := layout.Flex(1).Shrink()
		if sz, ok := fd.Elem.(Sizer); ok {
			nat := sz.NaturalWidth()
			size = layout.Fixed(nat).Shrink()
			if align == Stretch && nat > 0 {
				size = size.Grow(1)
			}
		}
		s.Items = append(s.Items, layout.Item{Comp: fd.Elem, Size: size})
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

// lines splits wrapping rows that do not fit into w into several rows.
func (f *Form[T]) lines(w int) []Row {
	rows := make([]Row, 0, len(f.rows))
	for _, r := range f.rows {
		if !r.Wrap {
			rows = append(rows, r)
			continue
		}
		line := Row{Align: r.Align}
		width := 0
		for i, fd := range r.Fields {
			nat := natural(fd.Elem, defaultWidth)
			if fd.Group {
				// the whole group, so it moves to a new line together
				nat = 0
				for j, g := range r.Fields[i:] {
					if j > 0 && g.Group {
						break
					}
					if n := natural(g.Elem, defaultWidth); n > 0 {
						nat += n + gap
					}
				}
				nat = max(0, nat-gap)
			}
			if len(line.Fields) > 0 && nat > 0 && width+gap+nat > w {
				rows = append(rows, line)
				line = Row{Align: r.Align}
				width = 0
			}
			line.Fields = append(line.Fields, fd)
			if n := natural(fd.Elem, defaultWidth); n > 0 {
				if width > 0 {
					width += gap
				}
				width += n
			}
		}
		rows = append(rows, line)
	}
	return rows
}

func (f *Form[T]) Render(c *kit.Ctx, w, h int) string {
	if f.Compact {
		w = min(w, f.NaturalWidth())
	}
	rows := f.lines(w)

	// measure rows
	xs := make([][]int, len(rows))
	ws := make([][]int, len(rows))
	heights := make([]int, len(rows))
	tops := make([]int, 0, len(rows))
	activeRow, total := 0, 0
	for ri, r := range rows {
		xs[ri], ws[ri] = f.layoutRow(c, r, w)
		for i, fd := range r.Fields {
			if view := c.Render(fd.Elem, ws[ri][i], max(h, 1)); view != "" {
				heights[ri] = max(heights[ri], lipgloss.Height(view))
			}
			if f.active >= 0 && fd.Elem == f.fields[f.active].Elem {
				activeRow = ri
			}
		}
		tops = append(tops, total)
		total += heights[ri]
	}

	// keep the active row visible
	if len(rows) > 0 {
		top, bottom := tops[activeRow], tops[activeRow]+heights[activeRow]
		if top < f.offset {
			f.offset = top
		}
		if bottom > f.offset+h {
			f.offset = bottom - h
		}
	}
	f.offset = max(0, min(f.offset, total-h))

	lines := make([]string, 0, len(rows))
	for ri, r := range rows {
		y := tops[ri] - f.offset
		if heights[ri] == 0 || y < 0 || y >= h {
			continue
		}
		rh := min(heights[ri], h-y)

		var parts []string
		cursor := 0
		for i, fd := range r.Fields {
			if pad := xs[ri][i] - cursor; pad > 0 {
				parts = append(parts, strings.Repeat(" ", pad))
			}
			view := c.RenderAt(fd.Elem, xs[ri][i], y, ws[ri][i], rh)
			parts = append(parts, lipgloss.NewStyle().Width(ws[ri][i]).Render(view))
			cursor = xs[ri][i] + ws[ri][i]
		}

		lines = append(lines, lipgloss.NewStyle().MaxHeight(rh).Render(lipgloss.JoinHorizontal(lipgloss.Top, parts...)))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}
