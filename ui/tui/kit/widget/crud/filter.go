// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package crud

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choose"
)

// Filter is a kind of filter the user adds with the toolbar's filter
// button; each active filter shows as a chip that enter edits and del
// removes. Build one with [OptionFilter], [FormFilter] or [FlagFilter].
type Filter[R any] struct {
	label fmt.Stringer
	// repeat allows the kind more than once; otherwise adding it again edits
	// the active one
	repeat bool
	// configure asks for the filter's data, starting from current (nil for a
	// new filter), and hands the result to done
	configure func(c *kit.Ctx, current any, done filterDone[R]) tea.Cmd
}

// filterDone receives a configured filter's data, chip text and match.
type filterDone[R any] func(data any, chip string, match func(R) bool) tea.Cmd

// Repeatable returns f allowed more than once.
func (f Filter[R]) Repeatable() Filter[R] { f.repeat = true; return f }

type FilterOption[R any] struct {
	Label fmt.Stringer
	Match func(R) bool
}

// OptionFilter picks one of the options in a list popup.
func OptionFilter[R any](label fmt.Stringer, options ...FilterOption[R]) Filter[R] {
	name := func(i int) string { return options[i].Label.String() }
	return Filter[R]{label: label, configure: func(c *kit.Ctx, current any, done filterDone[R]) tea.Cmd {
		at, _ := current.(int)
		choose.New(label, indices(len(options)), name).Current(at).Open(c, func(i int) tea.Cmd {
			return done(i, label.String()+": "+name(i), options[i].Match)
		})
		return nil
	}}
}

// FlagFilter is added without asking; label is also the chip text.
func FlagFilter[R any](label fmt.Stringer, match func(R) bool) Filter[R] {
	return Filter[R]{label: label, configure: func(c *kit.Ctx, _ any, done filterDone[R]) tea.Cmd {
		return done(nil, label.String(), match)
	}}
}

// FormFilter asks for data D in a form popup; build turns it into the chip
// text and the match, or an error shown to the user.
func FormFilter[R, D any](
	label fmt.Stringer, rows func() []form.Part,
	build func(D) (chip string, match func(R) bool, err error),
) Filter[R] {
	return Filter[R]{label: label, configure: func(c *kit.Ctx, current any, done filterDone[R]) tea.Cmd {
		f := popupForm[D](label, rows(), i18n.Text("crud.btn_apply"), func(c *kit.Ctx, d D) tea.Cmd {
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

// popupForm is a compact form popup with cancel and submit buttons; submit
// gets valid data and closes the popup itself.
func popupForm[D any](title fmt.Stringer, rows []form.Part, submit fmt.Stringer, apply func(c *kit.Ctx, d D) tea.Cmd) *form.Form[D] {
	return form.New[D](append(rows, form.Row(
		form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
		form.NewButton(submit, form.Do(form.Submit), keys.Save()),
	))...).
		WindowTitle(title).
		Compact().
		OnCancel(func(c *kit.Ctx) tea.Cmd { c.Close(); return nil }).
		OnSubmit(func(c *kit.Ctx, d D, err error) tea.Cmd {
			if err != nil {
				return showError(c, err)
			}
			return apply(c, d)
		})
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

func (l *List[R, ID]) addFilter(c *kit.Ctx, current []*active[R], add func(*active[R]) tea.Cmd) tea.Cmd {
	kinds := l.filterKinds
	start := func(k int) tea.Cmd { return l.startFilter(c, k, current, add) }
	if len(kinds) == 1 {
		return start(0)
	}
	name := func(k int) string { return kinds[k].label.String() }
	choose.New(i18n.Text("crud.add_filter_title"), indices(len(kinds)), name).Open(c, start)
	return nil
}

// startFilter configures a new filter of kind k, or edits the active one if
// the kind may not repeat.
func (l *List[R, ID]) startFilter(c *kit.Ctx, k int, current []*active[R], add func(*active[R]) tea.Cmd) tea.Cmd {
	kind := l.filterKinds[k]
	if !kind.repeat {
		if i := slices.IndexFunc(current, func(a *active[R]) bool { return a.kind == k }); i >= 0 {
			return l.filters.EditItem(c, current[i])
		}
	}
	return kind.configure(c, nil, func(data any, chip string, match func(R) bool) tea.Cmd {
		return add(&active[R]{k, data, chip, match})
	})
}

func (l *List[R, ID]) editFilter(c *kit.Ctx, a *active[R], set func(*active[R]) tea.Cmd) tea.Cmd {
	return l.filterKinds[a.kind].configure(c, a.data, func(data any, chip string, match func(R) bool) tea.Cmd {
		return set(&active[R]{a.kind, data, chip, match})
	})
}

func (l *List[R, ID]) matches(r R, query string) bool {
	if l.filters != nil {
		for _, a := range l.filters.Items() {
			if a.match != nil && !a.match(r) {
				return false
			}
		}
	}
	return query == "" || slices.ContainsFunc(l.columns, func(col widget.Column[R]) bool {
		return strings.Contains(strings.ToLower(col.Value(r)), query)
	})
}

func (l *List[R, ID]) query() string {
	if l.search == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(l.search.Value().(string)))
}

// setAll replaces the records; the columns are measured over all of them.
func (l *List[R, ID]) setAll(all []R) {
	l.all = all
	l.table.Measure(all)
	l.refilter()
}

// refilter shows the records passing search and filters; the table keeps
// the selected record selected if it is still shown.
func (l *List[R, ID]) refilter() {
	q := l.query()
	l.table.Show(slices.DeleteFunc(slices.Clone(l.all), func(r R) bool { return !l.matches(r, q) }))
	if l.toggleOn != nil {
		for i, r := range l.table.Items() {
			l.table.SetChecked(i, l.toggleOn(r))
		}
	}
}
