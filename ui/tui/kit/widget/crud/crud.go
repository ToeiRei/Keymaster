// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package crud is a list page over one kind of record: read-only, with
// single or multi selection, create and edit pages, delete, own actions,
// search, filters and view options. Build it with [New] and chain methods:
//
//	crud.New(singular, plural, id, list).Columns(cols...).
//		Create(crud.CreateForm(rows, create)).
//		Update(crud.UpdateForm(rows, toUpdate, update)).
//		Delete(del).Multi().Search()
package crud

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
)

// List is the list page. Push it on a router; create and edit pages are
// pushed on the same router and report back while the list stays mounted.
type List[R any, ID comparable] struct {
	singular, plural fmt.Stringer
	id               func(R) ID
	list             func(context.Context) ([]R, error)

	creator           Creator[R]
	updater           Updater[R, ID]
	del               func(context.Context, ID) error
	delMany           func(context.Context, []ID) error
	delQuestion       func([]R) fmt.Stringer
	open              func(*kit.Ctx, R) tea.Cmd
	actions           []Action[R]
	searchable        bool
	filterKinds       []Filter[R]
	groupings         []Grouping[R]
	hideable          []int
	reloadAfterChange bool
	// local lists records held in memory: no reload
	local bool
	// toggleOn and toggleSet are the flag the checkboxes show, see Toggles
	toggleOn  func(R) bool
	toggleSet func(R, bool) R

	columns []widget.Column[R]
	view    view
	table   *widget.Table[R]
	spinner *widget.Spinner
	loading bool
	ctx     *kit.Ctx
	// all loaded records; the table shows those passing search and filters
	all []R

	built bool
	ops   []Action[R]
	focus area

	bar        *form.Form[map[string]any]
	search     *form.Text
	filters    *form.Chips[*active[R]]
	viewButton *form.Button

	row     *form.Form[map[string]any]
	buttons []*opButton

	// layout cache of the last render
	barShown, rowShown bool
}

// [List] implements [kit.Component]
var _ kit.Component = (*List[any, int])(nil)

// [List] implements [kit.Container]
var _ kit.Container = (*List[any, int])(nil)

// [List] implements [kit.FocusSetter]
var _ kit.FocusSetter = (*List[any, int])(nil)

// [List] implements [kit.Keyed]
var _ kit.Keyed = (*List[any, int])(nil)

// [List] implements [kit.Handler]
var _ kit.Handler = (*List[any, int])(nil)

// [List] implements [kit.Mounter]
var _ kit.Mounter = (*List[any, int])(nil)

// [List] implements [kit.Titled]
var _ kit.Titled = (*List[any, int])(nil)

// [List] implements [reloader]
var _ reloader = (*List[any, int])(nil)

// New is a read-only list of the records list loads; id identifies a record.
// The chain methods add columns, operations, selection and the toolbar.
func New[R any, ID comparable](singular, plural fmt.Stringer, id func(R) ID, list func(context.Context) ([]R, error)) *List[R, ID] {
	l := &List[R, ID]{
		singular: singular,
		plural:   plural,
		id:       id,
		list:     list,
		view:     view{group: -1},
		spinner:  widget.NewSpinner(spinner.Points),
	}
	l.table = widget.NewTable[R]().ID(func(r R) string { return fmt.Sprint(id(r)) })
	return l
}

// NewLocal is a list of records held in memory, e.g. a working copy edited
// on the page: they show at once, and there is no reload to lose changes.
// [List.Records] has the current ones.
func NewLocal[R any, ID comparable](singular, plural fmt.Stringer, id func(R) ID, records []R) *List[R, ID] {
	l := New(singular, plural, id, func(context.Context) ([]R, error) { return nil, nil })
	l.local, l.all = true, slices.Clone(records)
	return l
}

// Columns sets the table columns.
func (l *List[R, ID]) Columns(cols ...widget.Column[R]) *List[R, ID] {
	l.columns = cols
	l.view.hidden = nil
	l.applyView()
	return l.changed()
}

// Create adds a create page (key a, button), see [CreateForm].
func (l *List[R, ID]) Create(cr Creator[R]) *List[R, ID] { l.creator = cr; return l.changed() }

// Update adds an edit page (key e, button), see [UpdateForm].
func (l *List[R, ID]) Update(up Updater[R, ID]) *List[R, ID] { l.updater = up; return l.changed() }

// Delete deletes one record. Several selected records are deleted one by
// one, unless [List.DeleteMany] is set.
func (l *List[R, ID]) Delete(fn func(ctx context.Context, id ID) error) *List[R, ID] {
	l.del = fn
	return l.changed()
}

// DeleteMany deletes the selected records in one call.
func (l *List[R, ID]) DeleteMany(fn func(ctx context.Context, ids []ID) error) *List[R, ID] {
	l.delMany = fn
	return l.changed()
}

// ConfirmDelete replaces the question asked before deleting, to say what
// else goes with the records.
func (l *List[R, ID]) ConfirmDelete(question func([]R) fmt.Stringer) *List[R, ID] {
	l.delQuestion = question
	return l
}

// Multi shows checkboxes; actions then act on the checked records.
func (l *List[R, ID]) Multi() *List[R, ID] { l.table.Multi(true); return l.changed() }

// Toggles shows a checkbox per record for a flag of it: on reads it, and
// space, enter, a click or a drag change it through set, which may refuse. Unlike
// [List.Multi] the checks are no selection, so actions act on the cursor row.
func (l *List[R, ID]) Toggles(on func(R) bool, set func(R, bool) R) *List[R, ID] {
	l.toggleOn, l.toggleSet = on, set
	l.table.Multi(true).Toggles(true).OnCheck(l.syncChecks)
	return l.changed()
}

// syncChecks writes the checks the user changed into the records.
func (l *List[R, ID]) syncChecks() {
	changed := map[ID]bool{}
	for i, r := range l.table.Items() {
		if on := l.table.IsChecked(i); on != l.toggleOn(r) {
			changed[l.id(r)] = on
		}
	}
	for i, r := range l.all {
		if on, ok := changed[l.id(r)]; ok {
			l.all[i] = l.toggleSet(r, on)
		}
	}
	l.refilter()
}

// Open runs on enter for the selected record, e.g. to show its details.
// With an edit page, e still edits.
func (l *List[R, ID]) Open(fn func(c *kit.Ctx, r R) tea.Cmd) *List[R, ID] {
	l.open = fn
	return l.changed()
}

// Actions adds own operations, see [One], [Many] and [Always].
func (l *List[R, ID]) Actions(as ...Action[R]) *List[R, ID] {
	l.actions = append(l.actions, as...)
	return l.changed()
}

// Menu adds operations to the action menu (m, a button) instead of the
// action row: a numbered popup lists those the selection allows, and a
// digit picks one. Their keys are not bound, so the list keeps its own.
func (l *List[R, ID]) Menu(as ...Action[R]) *List[R, ID] {
	for _, a := range as {
		a.menu = true
		l.actions = append(l.actions, a)
	}
	return l.changed()
}

// Search adds a search field matching the column texts (key /).
func (l *List[R, ID]) Search() *List[R, ID] { l.searchable = true; return l.changed() }

// Filters adds the filter kinds the user can add, see [OptionFilter],
// [FormFilter] and [FlagFilter].
func (l *List[R, ID]) Filters(fs ...Filter[R]) *List[R, ID] {
	l.filterKinds = append(l.filterKinds, fs...)
	return l.changed()
}

// Groupings adds the groupings the user picks in the view options, see
// [GroupBy].
func (l *List[R, ID]) Groupings(gs ...Grouping[R]) *List[R, ID] {
	l.groupings = append(l.groupings, gs...)
	return l.changed()
}

// HideableColumns lets the user hide the columns at these indices in the
// view options.
func (l *List[R, ID]) HideableColumns(cols ...int) *List[R, ID] {
	l.hideable = append(l.hideable, cols...)
	return l.changed()
}

// ReloadAfterChange reloads the list after a change instead of patching it.
func (l *List[R, ID]) ReloadAfterChange() *List[R, ID] {
	l.reloadAfterChange = true
	return l.changed()
}

// changed rebuilds operations and toolbars before the next use.
func (l *List[R, ID]) changed() *List[R, ID] { l.built = false; return l }

// build creates operations, the toolbar and the action row once.
func (l *List[R, ID]) build() {
	if l.built {
		return
	}
	l.built = true
	l.ops = l.buildOps()
	l.buildBar()
	l.buildRow()
	l.barShown, l.rowShown = l.bar != nil, l.row != nil
}

type reloader interface{ Reload() tea.Cmd }

// Reload reloads the list c belongs to, e.g. from an [Action].
func Reload(c *kit.Ctx) tea.Cmd {
	if r, ok := kit.Nearest[reloader](c); ok {
		return r.Reload()
	}
	return nil
}

// Records returns all loaded records, filtered or not.
func (l *List[R, ID]) Records() []R { return l.all }

// Visible returns the records passing search and filters.
func (l *List[R, ID]) Visible() []R { return l.table.Items() }

// Selected returns the record under the cursor.
func (l *List[R, ID]) Selected() (R, bool) { return l.table.Current() }

// Checked returns the checked records.
func (l *List[R, ID]) Checked() []R { return l.table.Checked() }

// DiscardGuard asks before a form throws away changes. Keeping the changes is
// the harmless answer and the click-outside action; discarding never is.
func DiscardGuard(c *kit.Ctx, discard func() tea.Cmd) tea.Cmd {
	choice.Open(c, i18n.Text("crud.discard_guard_question"),
		keep(),
		choice.Choice{Label: i18n.Text("crud.btn_discard"), Do: discard},
	)
	return nil
}

// keep is the harmless cancel answer of a confirmation.
func keep() choice.Choice {
	return choice.Choice{Label: i18n.Text("crud.btn_cancel"), Keys: []key.Binding{keys.Cancel()}, ClickOutside: true}
}

// failed reports err in a message popup; cancellation is not an error.
func failed(c *kit.Ctx, err error, text string, args ...any) tea.Cmd {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	message.Open(c, message.Error, i18n.Text(text, append(args, err.Error())...), nil)
	return nil
}

func showError(c *kit.Ctx, err error) tea.Cmd {
	message.Open(c, message.Error, i18n.RawText(err.Error()), nil)
	return nil
}
