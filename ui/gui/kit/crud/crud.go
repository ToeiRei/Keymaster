// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package crud is a page over one kind of record: a [table.Table] with a
// toolbar to create, edit, duplicate and delete records, own actions and
// filter toggles. Build it with [New] and chain methods:
//
//	crud.New("keys", "key", "keys", keyOf, load, cols...).
//		Create(newEditor).Edit(editEditor).Delete(del).
//		Action(crud.Action[Key]{ID: "keys_show", Label: "Show", Many: true, Do: show})
package crud

import (
	"context"
	"errors"
	"strconv"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// IDs of the editor dialog's buttons.
const (
	SaveID       = "crud_save"
	SaveAnywayID = "crud_save_anyway"
	CancelID     = "crud_cancel"
)

const (
	editorWidth = 600
	// editorChrome is the height of the dialog around the fields
	editorChrome = 220
)

// Editor is the dialog that creates or edits one record.
type Editor struct {
	Title string
	Form  *form.Form
	// Warn returns a warning to confirm before saving, "" for none; nil
	// never warns.
	Warn func() string
	// Save stores the form's values; it runs off the frame thread.
	Save func(context.Context) error
	// Opened, if set, runs when the dialog opens, e.g. to load extras.
	Opened func(w *gg.Window)
}

// Action is an own button of the toolbar.
type Action[R any] struct {
	ID, Label string
	// Many runs it on any number of selected records, at least one;
	// otherwise on exactly one.
	Many bool
	// Always runs it whatever is selected, also nothing.
	Always bool
	Do     func(w *gg.Window, rs []R)
	// Editor, instead of Do, opens the editor it returns for the records.
	Editor func(rs []R) *Editor
}

type filter[R any] struct {
	label string
	keep  func(R) bool
	on    bool
}

// List is the page. Only the frame thread may use it.
type List[R any] struct {
	id, singular, plural string
	load                 func(context.Context) ([]R, error)
	table                *table.Table[R]

	create func() *Editor
	edit   func(R) *Editor
	hold   Hold[R]
	// opening is set while the record to edit is being reserved; release ends
	// the reservation of the open editor
	opening   bool
	release   func()
	duplicate func(R) *Editor
	del       func(context.Context, []R) error
	question  func([]R) string
	actions   []Action[R]
	filters   []*filter[R]
	groupings []table.Grouping[R]
	// group is the index of the shown grouping, -1 for none
	group int
	// chips labels the toggle of the table's chip lines, "" for none
	chips string

	all     []R
	loaded  bool
	loading bool
	// gen drops the results of loads a newer one replaced
	gen int
	err error
}

// New is a list of the records load returns; id prefixes the IDs of its
// controls, singular and plural name the records in texts.
func New[R any](id, singular, plural string, key func(R) string, load func(context.Context) ([]R, error), cols ...table.Column[R]) *List[R] {
	l := &List[R]{id: id, singular: singular, plural: plural, load: load, group: -1}
	l.table = table.New(id+"_table", key, cols...).Multi().ColumnChooser().QuickFilter(i18n.T("crud.search_placeholder")).
		OnActivate(func(w *gg.Window, r R) {
			if l.edit != nil {
				l.openEdit(w, r)
			}
		})
	return l
}

// Create adds a button that opens fn's editor for a new record.
func (l *List[R]) Create(fn func() *Editor) *List[R] { l.create = fn; return l }

// Edit adds a button, Enter and double click to open fn's editor for one record.
func (l *List[R]) Edit(fn func(R) *Editor) *List[R] { l.edit = fn; return l }

// Hold reserves a record for an editor and returns it as it is now, with
// what ends the reservation; it also ends when ctx is done.
type Hold[R any] func(ctx context.Context, r R) (now R, release func(), err error)

// Hold reserves the record with fn before the editor of [List.Edit] opens,
// until it closes. If that fails, the error shows instead of the editor.
func (l *List[R]) Hold(fn Hold[R]) *List[R] { l.hold = fn; return l }

// Duplicate adds a button that opens fn's editor for a new record from one.
func (l *List[R]) Duplicate(fn func(R) *Editor) *List[R] { l.duplicate = fn; return l }

// Delete adds a button that deletes the selected records with fn, after asking.
func (l *List[R]) Delete(fn func(context.Context, []R) error) *List[R] { l.del = fn; return l }

// ConfirmDelete replaces the question asked before deleting, to say what
// else goes with the records.
func (l *List[R]) ConfirmDelete(question func([]R) string) *List[R] { l.question = question; return l }

// Action adds an own button.
func (l *List[R]) Action(a Action[R]) *List[R] { l.actions = append(l.actions, a); return l }

// Filter adds a toggle that shows only the records keep accepts.
func (l *List[R]) Filter(label string, keep func(R) bool) *List[R] {
	l.filters = append(l.filters, &filter[R]{label, keep, false})
	return l
}

// Groupings offers the groupings in the toolbar, besides none.
func (l *List[R]) Groupings(gs ...table.Grouping[R]) *List[R] {
	l.groupings = append(l.groupings, gs...)
	return l
}

// Chips shows the chips fn gives on a line under each record, with a
// toolbar toggle called label that hides them all.
func (l *List[R]) Chips(label string, fn func(R) []table.Chip) *List[R] {
	l.chips = label
	l.table.Chips(fn)
	return l
}

// ChipsID is the ID of the chip toggle of the list with the ID id.
func ChipsID(id string) string { return id + "_chips" }

// GroupID is the ID of the grouping select of the list with the ID id.
func GroupID(id string) string { return id + "_group" }

// SetGroup shows grouping i of [List.Groupings], -1 for none.
func (l *List[R]) SetGroup(i int) {
	if i < 0 || i >= len(l.groupings) {
		l.group = -1
		l.table.GroupBy(nil)
		return
	}
	l.group = i
	l.table.GroupBy(&l.groupings[i])
}

// Table is the list's table.
func (l *List[R]) Table() *table.Table[R] { return l.table }

// Reload loads the records again; the selection keeps those still there.
func (l *List[R]) Reload(w *gg.Window) {
	l.gen++
	gen := l.gen
	l.loading = true
	kit.Load(w, l.load, func(_ *gg.Window, rs []R, err error) {
		if gen != l.gen {
			return
		}
		l.loading, l.loaded, l.err = false, true, err
		if err == nil {
			l.all = rs
			l.apply()
		}
	})
}

// apply hands the records the filters let through to the table.
func (l *List[R]) apply() {
	shown := make([]R, 0, len(l.all))
outer:
	for _, r := range l.all {
		for _, f := range l.filters {
			if f.on && !f.keep(r) {
				continue outer
			}
		}
		shown = append(shown, r)
	}
	l.table.SetItems(shown)
}

// View is the page: toolbar, status and table. The first view loads.
func (l *List[R]) View(w *gg.Window) gg.View {
	if !l.loaded && !l.loading {
		l.Reload(w)
	}
	content := []gg.View{l.toolbar()}
	if s := l.status(); s != "" {
		content = append(content, kit.Muted(s))
	}
	if l.err != nil {
		content = append(content, kit.Styled(i18n.T("crud.error_loading", l.plural, l.err), gg.CurrentTheme().TextStyleError))
	}
	content = append(content, l.table.View(w))
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, Content: content})
}

func (l *List[R]) status() string {
	switch n := len(l.table.Selected()); {
	case l.loading && !l.loaded:
		return i18n.T("crud.loading", l.plural)
	case n > 1:
		return i18n.T("crud.selected_count", n)
	}
	return ""
}

func (l *List[R]) toolbar() gg.View {
	sel := l.table.Selected()
	one := len(sel) == 1
	var buttons []gg.View
	if l.create != nil {
		buttons = append(buttons, kit.Button(l.id+"_create", i18n.T("crud.btn_create"), func(w *gg.Window) { l.open(w, l.create()) }))
	}
	if l.edit != nil {
		buttons = append(buttons, kit.Button(l.id+"_edit", i18n.T("crud.btn_edit"), func(w *gg.Window) {
			if s := l.table.Selected(); len(s) == 1 {
				l.openEdit(w, s[0])
			}
		}, kit.Disabled(!one)))
	}
	if l.duplicate != nil {
		buttons = append(buttons, kit.Button(l.id+"_duplicate", i18n.T("crud.btn_duplicate"), func(w *gg.Window) {
			if s := l.table.Selected(); len(s) == 1 {
				l.open(w, l.duplicate(s[0]))
			}
		}, kit.Disabled(!one)))
	}
	if l.del != nil {
		buttons = append(buttons, kit.Button(l.id+"_delete", i18n.T("crud.delete"), l.confirmDelete, kit.Disabled(len(sel) == 0)))
	}
	for _, a := range l.actions {
		ok := a.Always || one || a.Many && len(sel) > 0
		buttons = append(buttons, kit.Button(a.ID, a.Label, func(w *gg.Window) {
			s := l.table.Selected()
			fits := a.Always || len(s) == 1 || a.Many && len(s) > 0
			switch {
			case !fits:
			case a.Editor != nil:
				l.open(w, a.Editor(s))
			default:
				a.Do(w, s)
			}
		}, kit.Disabled(!ok)))
	}
	for i, f := range l.filters {
		buttons = append(buttons, gg.Checkbox(gg.CheckboxCfg{
			ID:       l.id + "_filter_" + string(rune('a'+i)),
			Label:    f.label,
			Selected: f.on,
			OnClick:  func(ctx gg.EventCtx) { f.on = !f.on; l.apply(); ctx.Consume() },
		}))
	}
	if l.chips != "" {
		buttons = append(buttons, gg.Checkbox(gg.CheckboxCfg{
			ID:       ChipsID(l.id),
			Label:    l.chips,
			Selected: l.table.ChipsShown(),
			OnClick:  func(ctx gg.EventCtx) { l.table.ShowChips(!l.table.ChipsShown()); ctx.Consume() },
		}))
	}
	if len(l.groupings) > 0 {
		buttons = append(buttons, l.groupSelect())
	}
	buttons = append(buttons, kit.Button(l.id+"_reload", i18n.T("crud.reload"), l.Reload))
	return gg.Wrap(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingSmall, VAlign: gg.VAlignMiddle, Content: buttons})
}

// groupSelect picks the grouping: "Group by: Tag".
func (l *List[R]) groupSelect() gg.View {
	label := func(name string) string { return i18n.T("crud.group_by") + ": " + name }
	opts := []gg.SelectOption{{Label: label(i18n.T("crud.group_none")), Value: "-1"}}
	for i, g := range l.groupings {
		opts = append(opts, gg.SelectOption{Label: label(g.Label), Value: strconv.Itoa(i)})
	}
	return gg.Select(gg.SelectCfg{
		ID:       GroupID(l.id),
		Options:  opts,
		Selected: []string{strconv.Itoa(l.group)},
		MinWidth: 200,
		A11YCfg:  gg.A11YCfg{A11YLabel: i18n.T("crud.group_by")},
		OnSelect: func(values []string, ctx gg.EventCtx) {
			if len(values) == 0 {
				return
			}
			if i, err := strconv.Atoi(values[len(values)-1]); err == nil {
				l.SetGroup(i)
			}
			ctx.Consume()
		},
	})
}

func (l *List[R]) confirmDelete(w *gg.Window) {
	rs := l.table.Selected()
	if len(rs) == 0 {
		return
	}
	question := i18n.T("crud.confirm_delete", l.singular)
	if len(rs) > 1 {
		question = i18n.T("crud.confirm_delete_many", len(rs), l.plural)
	}
	if l.question != nil {
		question = l.question(rs)
	}
	kit.Confirm(w, i18n.T("crud.delete"), question, func(w *gg.Window) {
		kit.Go(w, func(ctx context.Context) error { return l.del(ctx, rs) }, func(w *gg.Window, err error) {
			if err != nil {
				kit.Error(w, i18n.T("crud.delete"), errors.New(i18n.T("crud.error_deleting", l.singular, err)))
			}
			l.Reload(w)
		})
	})
}

// editing is an open editor dialog.
type editing struct {
	e         *Editor
	warning   string
	confirmed bool
	err       string
	saving    bool
	closed    bool
}

type held[R any] struct {
	now     R
	release func()
}

func (l *List[R]) openEdit(w *gg.Window, r R) {
	if l.hold == nil {
		l.open(w, l.edit(r))
		return
	}
	if l.opening {
		return
	}
	l.opening = true
	kit.Load(w, func(ctx context.Context) (held[R], error) {
		now, release, err := l.hold(ctx, r)
		return held[R]{now, release}, err
	}, func(w *gg.Window, h held[R], err error) {
		l.opening = false
		if err != nil {
			kit.Error(w, i18n.T("crud.btn_edit"), errors.New(i18n.T("crud.error_opening", l.singular, err)))
			return
		}
		l.open(w, l.edit(h.now))
		l.release = h.release
	})
}

// letGo ends the reservation of the open editor, if any.
func (l *List[R]) letGo() {
	if l.release != nil {
		l.release()
		l.release = nil
	}
}

func (l *List[R]) open(w *gg.Window, e *Editor) {
	// an editor that another dialog replaced never closed
	l.letGo()
	if e == nil {
		return
	}
	ed := &editing{e: e}
	l.show(w, ed, "")
	if e.Opened != nil {
		e.Opened(w)
	}
}

// show opens the dialog with the focus on the button called focus, or on the
// first field if it is "".
func (l *List[R]) show(w *gg.Window, ed *editing, focus string) {
	kit.Dialog(w, gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      ed.e.Title,
		Width:      editorWidth,
		FocusID:    focus,
		CustomView: func(w *gg.Window) gg.View { return l.editorView(w, ed) },
		OnCancelNo: func(*gg.Window) { ed.closed = true; l.letGo() },
	})
}

func (l *List[R]) editorView(w *gg.Window, ed *editing) gg.View {
	t := gg.CurrentTheme()
	// the fields scroll, so the buttons stay in reach on small windows
	content := []gg.View{kit.Scroll(w, l.id+"_editor", editorChrome, ed.e.Form.View(w))}
	if ed.warning != "" {
		content = append(content, kit.Styled(ed.warning, t.TextStyleWarning))
	}
	if ed.err != "" {
		content = append(content, kit.Styled(ed.err, t.TextStyleError))
	}
	cancel := kit.Button(CancelID, i18n.T("crud.btn_cancel"), func(w *gg.Window) { ed.closed = true; l.letGo(); w.DialogDismiss() })
	save := kit.PrimaryButton(SaveID, i18n.T("crud.btn_save"), func(w *gg.Window) { l.save(w, ed, false) }, kit.Disabled(ed.saving))
	if ed.warning != "" {
		save = kit.PrimaryButton(SaveAnywayID, i18n.T("crud.btn_save_anyway"), func(w *gg.Window) { l.save(w, ed, true) }, kit.Disabled(ed.saving))
	}
	content = append(content, kit.Buttons(cancel, save))
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: content})
}

func (l *List[R]) save(w *gg.Window, ed *editing, anyway bool) {
	ed.err = ""
	if !ed.e.Form.Validate() {
		ed.warning = ""
		return
	}
	if anyway {
		ed.confirmed = true
	}
	if !ed.confirmed && ed.e.Warn != nil {
		if s := ed.e.Warn(); s != "" {
			ed.warning = s
			l.show(w, ed, SaveAnywayID)
			return
		}
	}
	ed.saving = true
	kit.Go(w, ed.e.Save, func(w *gg.Window, err error) {
		ed.saving = false
		if err != nil {
			ed.err = err.Error()
			return
		}
		if !ed.closed {
			ed.closed = true
			l.letGo()
			w.DialogDismiss()
		}
		l.Reload(w)
	})
}
