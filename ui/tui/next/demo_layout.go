// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package next

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/layout"
)

// demoLayout shows form row alignment and Stack justify/grow/shrink; resize
// the terminal to see rows shrink and wrap.
type demoLayout struct {
	root *layout.Stack
}

// [demoLayout] implements [kit.Component]
var _ kit.Component = (*demoLayout)(nil)

// [demoLayout] implements [kit.Container]
var _ kit.Container = (*demoLayout)(nil)

// [demoLayout] implements [kit.Keyed]
var _ kit.Keyed = (*demoLayout)(nil)

// [demoLayout] implements [kit.Titled]
var _ kit.Titled = (*demoLayout)(nil)

func newDemoLayout() *demoLayout {
	btn := func(id, label string) form.Field { return form.F(id, form.NewButton(i18n.RawText(label), nil)) }
	var rows []form.Row
	for _, a := range []struct {
		name  string
		align form.Align
	}{{"Stretch", form.Stretch}, {"Left", form.Left}, {"Center", form.Center}, {"Right", form.Right}, {"SpaceBetween", form.SpaceBetween}} {
		rows = append(rows, form.Line(
			form.F("_l"+a.name, form.NewLabel(i18n.RawText(a.name))),
			btn("_a"+a.name, "Short"),
			btn("_b"+a.name, "A longer button"),
			btn("_c"+a.name, "Medium one"),
		).Aligned(a.align))
	}
	rows = append(rows, form.Line(
		form.F("_wl", form.NewLabel(i18n.RawText("Wrapping"))),
		btn("_w1", "One"), btn("_w2", "Two"),
		btn("_w3", "Group A").Grouped(), btn("_w4", "Group B"),
		btn("_w5", "Group C").Grouped(), btn("_w6", "Group D"),
	).Aligned(form.Left).Wrapping())
	f := form.New[map[string]any](rows...)

	justify := func(name string, j layout.Justify) layout.Item {
		inner := layout.NewStack(layout.Horizontal,
			layout.Item{Comp: block{}, Size: layout.Fixed(6)},
			layout.Item{Comp: block{}, Size: layout.Fixed(10)},
			layout.Item{Comp: block{}, Size: layout.Fixed(4)},
		)
		inner.Gap, inner.Justify = 1, j
		return line(name, inner)
	}
	sized := func(name string, sizes ...layout.Size) layout.Item {
		inner := &layout.Stack{Axis: layout.Horizontal, Gap: 1}
		for _, s := range sizes {
			inner.Items = append(inner.Items, layout.Item{Comp: block{}, Size: s})
		}
		return line(name, inner)
	}

	root := layout.NewStack(layout.Vertical,
		layout.Item{Comp: caption("Form rows (Tab moves focus)"), Size: layout.Fixed(1)},
		layout.Item{Comp: f, Size: layout.Fit()},
		layout.Item{Comp: caption(""), Size: layout.Fixed(1)},
		layout.Item{Comp: caption("Stack: blocks show their width"), Size: layout.Fixed(1)},
		justify("Start", layout.Start),
		justify("Center", layout.Center),
		justify("End", layout.End),
		justify("SpaceBetween", layout.SpaceBetween),
		sized("4+g1 8+g2 g1", layout.Fixed(4).Grow(1), layout.Fixed(8).Grow(2), layout.Flex(1)),
		sized("4s 30s 30s", layout.Fixed(4).Shrink(), layout.Fixed(30).Shrink(), layout.Fixed(30).Shrink()),
		sized("30 30s", layout.Fixed(30), layout.Fixed(30).Shrink()),
	)
	root.FocusFn = func(int) int { return 1 }
	return &demoLayout{root}
}

// line puts a fixed-width caption before content.
func line(name string, content kit.Component) layout.Item {
	return layout.Item{Comp: layout.NewStack(layout.Horizontal,
		layout.Item{Comp: caption(name), Size: layout.Fixed(14)},
		layout.Item{Comp: content, Size: layout.Flex(1)},
	), Size: layout.Fixed(1)}
}

func (d *demoLayout) Title() string               { return "Layout" }
func (d *demoLayout) Children() []kit.Component   { return []kit.Component{d.root} }
func (d *demoLayout) FocusedChild() kit.Component { return d.root }

func (d *demoLayout) Bindings(c *kit.Ctx) []kit.Binding {
	return []kit.Binding{{Key: keys.Back(), Do: func(c *kit.Ctx) tea.Cmd {
		if r, ok := kit.Nearest[*layout.Router](c); ok {
			r.Pop()
		}
		return nil
	}}}
}

func (d *demoLayout) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(d.root, 0, 0, w, h) }

// caption is a line of muted text.
type caption string

// [caption] implements [kit.Component]
var _ kit.Component = caption("")

func (s caption) Render(c *kit.Ctx, w, h int) string { return c.Theme().Muted.Render(string(s)) }

// block fills its box and shows its width.
type block struct{}

// [block] implements [kit.Component]
var _ kit.Component = block{}

func (block) Render(c *kit.Ctx, w, h int) string {
	return c.Theme().Selected.Width(w).Align(lipgloss.Center).Render(fmt.Sprint(w))
}
