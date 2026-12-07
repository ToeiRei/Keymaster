// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/i18n"
	"github.com/toeirei/keymaster/ui/tui/kit"
	"github.com/toeirei/keymaster/ui/tui/kit/form"
	"github.com/toeirei/keymaster/ui/tui/next/popups/choose"
)

// Filter narrows the list to records matching the chosen option. The first
// option is the initial one; an option with a nil Match passes everything.
type Filter[R any] struct {
	Label   fmt.Stringer
	Options []FilterOption[R]
}

type FilterOption[R any] struct {
	Label fmt.Stringer
	Match func(R) bool
}

// barButton is an operation button that hides when the toolbar is too narrow;
// the key still works then.
type barButton struct {
	*form.Button
	hidden *bool
}

// [barButton] implements [form.Element]
var _ form.Element = (*barButton)(nil)

// [barButton] implements [form.Sizer]
var _ form.Sizer = (*barButton)(nil)

func (b *barButton) Focusable() bool { return !*b.hidden && b.Button.Focusable() }

func (b *barButton) NaturalWidth() int {
	if *b.hidden {
		return 0
	}
	return b.Button.NaturalWidth()
}

func (b *barButton) Render(c *kit.Ctx, w, h int) string {
	if *b.hidden {
		return ""
	}
	return b.Button.Render(c, w, h)
}

// buildBar returns nil when there is nothing to put in the toolbar.
func (l *List[R, C, U, ID]) buildBar() *form.Form[map[string]any] {
	var fields []form.Field
	for i, o := range l.ops {
		if o.label == nil {
			continue
		}
		do := o.do
		// an action done by button leaves focus on the table it acts on
		press := func(c *kit.Ctx) tea.Cmd { l.onBar = false; return do(c) }
		b := &barButton{form.NewButton(o.label, press), &l.compact}
		l.buttons = append(l.buttons, b)
		fields = append(fields, form.F(fmt.Sprintf("op.%d", i), b))
	}
	group := len(fields)
	if l.cfg.Search {
		l.search = form.NewText(nil, i18n.Text("crud.search_placeholder"))
		l.search.OnEnter = l.toTable
		l.search.Width = 16
		fields = append(fields, form.F("search", l.search))
	}
	for i, f := range l.cfg.Filters {
		if len(f.Options) == 0 {
			continue
		}
		indices := make([]int, len(f.Options))
		for j := range indices {
			indices[j] = j
		}
		label := func(j int) string { return f.Options[j].Label.String() }
		p := form.NewPicker(nil, func(c *kit.Ctx, current int, set func(int) tea.Cmd) tea.Cmd {
			choose.Open(c, f.Label, indices, label, current, set)
			return nil
		}, func(j int) string { return f.Label.String() + ": " + label(j) })
		l.filters = append(l.filters, p)
		fields = append(fields, form.F(fmt.Sprintf("filter.%d", i), p))
	}
	if len(fields) == 0 {
		return nil
	}
	if group < len(fields) {
		// search and filters wrap together, below the buttons
		fields[group] = fields[group].Grouped()
	}
	bar := form.New[map[string]any](form.Line(fields...).Wrapping())
	bar.Align = form.Left
	bar.OnChange = func(*kit.Ctx) tea.Cmd { l.refilter(); return nil }
	bar.Exit = func(c *kit.Ctx, _ form.Action) tea.Cmd { return l.toTable(c) }
	return bar
}

func rowWidth(widths ...int) int {
	total, shown := 0, 0
	for _, w := range widths {
		if w > 0 {
			total += w
			shown++
		}
	}
	return total + max(0, shown-1)
}

// layoutBar decides for width w: one line, buttons and the rest on two
// lines, or without buttons (their keys still work). The bar is hidden when
// even that does not fit; layoutBar then returns false.
func (l *List[R, C, U, ID]) layoutBar(w int) bool {
	l.compact = false
	var buttons, rest []int
	for _, b := range l.buttons {
		buttons = append(buttons, b.NaturalWidth())
	}
	if l.search != nil {
		rest = append(rest, l.search.NaturalWidth())
	}
	for _, p := range l.filters {
		rest = append(rest, p.NaturalWidth())
	}
	b, r := rowWidth(buttons...), rowWidth(rest...)
	if b <= w && r <= w {
		return b+r > 0
	}
	l.compact = true
	return r > 0 && r <= w
}

func (l *List[R, C, U, ID]) matches(r R) bool {
	for i, p := range l.filters {
		opt := l.cfg.Filters[i].Options[p.Value().(int)]
		if opt.Match != nil && !opt.Match(r) {
			return false
		}
	}
	if l.search == nil {
		return true
	}
	q := strings.ToLower(strings.TrimSpace(l.search.Value().(string)))
	if q == "" {
		return true
	}
	for _, col := range l.cfg.Columns {
		if strings.Contains(strings.ToLower(col.Value(r)), q) {
			return true
		}
	}
	return false
}

// refilter shows the records passing search and filters and keeps the
// selected record selected if it is still shown.
func (l *List[R, C, U, ID]) refilter() {
	sel, had := l.table.Selected()
	var visible []R
	for _, r := range l.all {
		if l.matches(r) {
			visible = append(visible, r)
		}
	}
	l.table.SetRows(visible)
	if had {
		l.selectID(l.cfg.ID(sel))
	}
}

func (l *List[R, C, U, ID]) selectID(id ID) {
	if i := slices.IndexFunc(l.table.Rows, func(r R) bool { return l.cfg.ID(r) == id }); i >= 0 {
		l.table.Cursor = i
	}
}
