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
	"github.com/toeirei/keymaster/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/ui/tui/next/popups/choose"
	"github.com/toeirei/keymaster/ui/tui/next/popups/message"
)

// Filter is a kind of filter the user adds with the toolbar's filter
// button; each active filter shows as a chip that enter edits and del
// removes. Build one with [OptionFilter], [FormFilter] or [FlagFilter].
type Filter[R any] struct {
	Label fmt.Stringer
	// Repeat allows the kind more than once; otherwise adding it again edits
	// the active one.
	Repeat bool
	// configure asks for the filter's data, starting from current (nil for a
	// new filter), and hands the result to done.
	configure func(c *kit.Ctx, current any, done filterDone[R]) tea.Cmd
}

// filterDone receives a configured filter's data, chip text and match.
type filterDone[R any] func(data any, chip string, match func(R) bool) tea.Cmd

// Repeatable returns f allowed more than once.
func (f Filter[R]) Repeatable() Filter[R] { f.Repeat = true; return f }

type FilterOption[R any] struct {
	Label fmt.Stringer
	Match func(R) bool
}

// OptionFilter picks one of the options in a list popup.
func OptionFilter[R any](label fmt.Stringer, options ...FilterOption[R]) Filter[R] {
	name := func(i int) string { return options[i].Label.String() }
	return Filter[R]{Label: label, configure: func(c *kit.Ctx, current any, done filterDone[R]) tea.Cmd {
		at, _ := current.(int)
		choose.New(label, indices(len(options)), name).Current(at).Open(c, func(i int) tea.Cmd {
			return done(i, label.String()+": "+name(i), options[i].Match)
		})
		return nil
	}}
}

// FlagFilter is added without asking; label is also the chip text.
func FlagFilter[R any](label fmt.Stringer, match func(R) bool) Filter[R] {
	return Filter[R]{Label: label, configure: func(c *kit.Ctx, _ any, done filterDone[R]) tea.Cmd {
		return done(nil, label.String(), match)
	}}
}

// FormFilter asks for data D in a form popup; build turns it into the chip
// text and the match, or an error shown to the user.
func FormFilter[R, D any](
	label fmt.Stringer, rows func() []form.Part,
	build func(D) (chip string, match func(R) bool, err error),
) Filter[R] {
	return Filter[R]{Label: label, configure: func(c *kit.Ctx, current any, done filterDone[R]) tea.Cmd {
		f := form.New[D](append(rows(), form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("crud.btn_apply"), form.Do(form.Submit), keys.Save()),
		))...).
			WindowTitle(label).
			Compact().
			OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
			OnSubmit(func(c *kit.Ctx, d D, err error) tea.Cmd {
				if err != nil {
					return showError(c, err)
				}
				chip, match, err := build(d)
				if err != nil {
					return showError(c, err)
				}
				c.Close()
				return done(d, chip, match)
			})
		if d, ok := current.(D); ok {
			f.SetInitial(d)
		}
		c.Open(f)
		return nil
	}}
}

func showError(c *kit.Ctx, err error) tea.Cmd {
	message.Open(c, message.Error, i18n.RawText(err.Error()), nil)
	return nil
}

// indices returns 0 to n-1, the items of a choose popup over n options.
func indices(n int) []int {
	is := make([]int, n)
	for i := range n {
		is[i] = i
	}
	return is
}

// active is a filter the user added.
type active[R any] struct {
	kind  int
	data  any
	chip  string
	match func(R) bool
}

func (l *List[R, C, U, ID]) addFilter(c *kit.Ctx, current []*active[R], add func(*active[R]) tea.Cmd) tea.Cmd {
	kinds := l.cfg.Filters
	start := func(k int) tea.Cmd { return l.startFilter(c, k, current, add) }
	if len(kinds) == 1 {
		return start(0)
	}
	name := func(k int) string { return kinds[k].Label.String() }
	choose.New(i18n.Text("crud.add_filter_title"), indices(len(kinds)), name).Open(c, start)
	return nil
}

// startFilter configures a new filter of kind k, or edits the active one if
// the kind may not repeat.
func (l *List[R, C, U, ID]) startFilter(c *kit.Ctx, k int, current []*active[R], add func(*active[R]) tea.Cmd) tea.Cmd {
	kind := l.cfg.Filters[k]
	if !kind.Repeat {
		if i := slices.IndexFunc(current, func(a *active[R]) bool { return a.kind == k }); i >= 0 {
			return l.filters.EditItem(c, current[i])
		}
	}
	return kind.configure(c, nil, func(data any, chip string, match func(R) bool) tea.Cmd {
		return add(&active[R]{k, data, chip, match})
	})
}

func (l *List[R, C, U, ID]) editFilter(c *kit.Ctx, a *active[R], set func(*active[R]) tea.Cmd) tea.Cmd {
	return l.cfg.Filters[a.kind].configure(c, a.data, func(data any, chip string, match func(R) bool) tea.Cmd {
		return set(&active[R]{a.kind, data, chip, match})
	})
}

// barButton is an operation button that hides when the toolbar is too narrow;
// the key still works then.
type barButton struct {
	*form.Button
	hidden *bool
}

// [barButton] implements [form.Element]
var _ form.Element = (*barButton)(nil)

// [barButton] implements [form.Part]
var _ form.Part = (*barButton)(nil)

// [barButton] implements [form.Sizer]
var _ form.Sizer = (*barButton)(nil)

func (b *barButton) Elements() []form.Element { return []form.Element{b} }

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
	var buttons, rest []form.Element
	for _, o := range l.ops {
		if o.label == nil {
			continue
		}
		do := o.do
		// an action done by button leaves focus on the table it acts on
		press := func(c *kit.Ctx) tea.Cmd { l.onBar = false; return do(c) }
		b := &barButton{form.NewButton(o.label, press), &l.compact}
		l.buttons = append(l.buttons, b)
		buttons = append(buttons, b)
	}
	if l.cfg.Search {
		l.search = form.NewText("search", nil).
			Placeholder(i18n.Text("crud.search_placeholder")).OnEnter(l.toTable).Width(16)
		rest = append(rest, l.search)
	}
	if len(l.cfg.Filters) > 0 {
		l.filters = form.NewChips("filters", nil, func(a *active[R]) string { return a.chip }, l.addFilter).
			AddLabel(i18n.Text("crud.add_filter")).Edit(l.editFilter)
		rest = append(rest, l.filters)
	}
	if len(buttons)+len(rest) == 0 {
		return nil
	}
	// search and filters wrap together, below the buttons
	return form.New[map[string]any](form.Row(buttons...).Group(rest...).Left().Wrapping()).
		OnChange(func(*kit.Ctx) tea.Cmd { l.refilter(); return nil }).
		OnEdge(func(c *kit.Ctx, _ form.Action) tea.Cmd { return l.toTable(c) })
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
	if l.filters != nil {
		// chips wrap, so the filter button is what has to fit
		rest = append(rest, l.filters.MinWidth())
	}
	b, r := rowWidth(buttons...), rowWidth(rest...)
	if b <= w && r <= w {
		return b+r > 0
	}
	l.compact = true
	return r > 0 && r <= w
}

func (l *List[R, C, U, ID]) matches(r R, query string) bool {
	if l.filters != nil {
		for _, a := range l.filters.Items() {
			if a.match != nil && !a.match(r) {
				return false
			}
		}
	}
	return query == "" || slices.ContainsFunc(l.cfg.Columns, func(col widget.Column[R]) bool {
		return strings.Contains(strings.ToLower(col.Value(r)), query)
	})
}

func (l *List[R, C, U, ID]) query() string {
	if l.search == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(l.search.Value().(string)))
}

// refilter shows the records passing search and filters; the table keeps
// the selected record selected if it is still shown.
func (l *List[R, C, U, ID]) refilter() {
	q := l.query()
	l.table.SetItems(slices.DeleteFunc(slices.Clone(l.all), func(r R) bool { return !l.matches(r, q) }))
}

func (l *List[R, C, U, ID]) selectID(id ID) {
	if i := slices.IndexFunc(l.table.Items(), func(r R) bool { return l.cfg.ID(r) == id }); i >= 0 {
		l.table.SetCursor(i)
	}
}
