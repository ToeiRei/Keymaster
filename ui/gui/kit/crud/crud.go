// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package crud is a page over one kind of record: a [table.Table] with a
// search, filters and groupings above it, and buttons and menus to create,
// edit, duplicate and delete records and for own actions. Build it with
// [New] and chain methods:
//
//	crud.New("keys", "key", "keys", keyOf, load, cols...).
//		Create(newEditor).Edit(editEditor).Delete(del).
//		Action(crud.Action[Key]{ID: "keys_show", Label: "Show", Many: true, Do: show})
package crud

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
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
	// gap is between the parts of the page, detailGap beside the details.
	gap, detailGap = 12, 16
	// detailWidth is what the details take beside the table, detailLeast if
	// that has less than tableRest else. They go with a tableLeast.
	detailWidth, detailLeast, tableRest, tableLeast = 340, 292, 520, 384
	// maxButtons are the actions beside the count, the others are in a menu
	maxButtons = 4
	// patience is how long loading goes unmentioned
	patience = 250 * time.Millisecond
	// typing is how long a [List.Paged] list waits for more of the search
	typing = 200 * time.Millisecond
)

// Editor is the dialog that creates or edits one record.
type Editor struct {
	Title string
	Form  *form.Form
	// SaveLabel is the verb on the button that saves, "" for Save.
	SaveLabel string
	// Warn returns a warning to confirm before saving, "" for none; nil
	// never warns.
	Warn func() string
	// Save stores the form's values; it runs off the frame thread.
	Save func(context.Context) error
	// Opened, if set, runs when the dialog opens, e.g. to load extras.
	Opened func(w *gg.Window)
}

// Action is an own action on the selected records. It is a button while
// records are selected, and in the menu of a row.
type Action[R any] struct {
	ID, Label string
	// Icon is one of the stage's icons, "" for none.
	Icon string
	// Many runs it on any number of selected records, at least one;
	// otherwise on exactly one.
	Many bool
	// Always runs it whatever is selected, also nothing; its button is
	// beside Create.
	Always bool
	// Main puts it before Edit; Line draws a line above it in a menu.
	Main, Line bool
	// For tells which records it is for, nil for all; it is offered only if
	// all the selected ones are.
	For func(R) bool
	// Danger marks what destroys something.
	Danger bool
	// Key is its shortcut, if it has one.
	Key kit.Command
	Do  func(w *gg.Window, rs []R)
	// Editor, instead of Do, opens the editor it returns for the records.
	Editor func(rs []R) *Editor
}

// fits tells whether the action runs on rs.
func (a Action[R]) fits(rs []R) bool {
	if a.Always {
		return true
	}
	if len(rs) != 1 && (!a.Many || len(rs) == 0) {
		return false
	}
	return a.For == nil || !slices.ContainsFunc(rs, func(r R) bool { return !a.For(r) })
}

type filter[R any] struct {
	id, icon, label string
	options         func() []stage.Option
	keep            func(r R, values []string) bool
	values          []string
}

// Blank is what a list without records shows.
type Blank struct {
	// Picture draws what would be here; nil shows none.
	Picture func(*stage.Stage) gg.View
	// Title and Text tell what this is for and how to begin.
	Title, Text string
	// Buttons stand beside the one to create a record.
	Buttons func() []gg.View
}

// List is the page. Only the frame thread may use it.
type List[R any] struct {
	// last is the record whose details showed last
	last                 R
	id, singular, plural string
	load                 func(context.Context) ([]R, error)
	table                *table.Table[R]

	create      func() *Editor
	createDo    func(*gg.Window)
	createLabel string
	edit        func(R) *Editor
	hold        Hold[R]
	// opening is set while the record to edit is being reserved; release ends
	// the reservation of the open editor
	opening   bool
	release   func()
	editDo    func(*gg.Window, R)
	openDo    func(*gg.Window, R)
	duplicate func(R) *Editor
	del       func(context.Context, []R) error
	question  func([]R) string
	actions   []Action[R]
	// toggles are the [List.Filter]s, shown together in one picker
	toggles   []string
	keeps     []func(R) bool
	on        []string
	filters   []*filter[R]
	groupings []table.Grouping[R]
	// group is the index of the shown grouping, -1 for none
	group  int
	blank  Blank
	detail func(s *stage.Stage, r R, width float32) gg.View
	// sided is set while the details are beside the table; back focuses the
	// way back from details alone
	sided bool
	back  kit.Focuser
	// headed lists leave Create and Reload to the page's header
	headed, noColumns bool
	// page replaces load for a [List.Paged] list; asked is what it was last
	// asked for, stop ends the load it began
	page  func(q Query, fresh bool) func(context.Context) ([]R, error)
	asked string
	stop  context.CancelFunc
	// ownOptions leaves the key of the view options to the page
	ownOptions bool

	search  string
	all     []R
	loaded  bool
	loading bool
	// slow is set once loading takes longer than patience
	slow bool
	// gen drops the results of loads a newer one replaced
	gen int
	err error
}

// New is a list of the records load returns; id prefixes the IDs of its
// controls, singular and plural name the records in texts.
func New[R any](id, singular, plural string, key func(R) string, load func(context.Context) ([]R, error), cols ...table.Column[R]) *List[R] {
	l := &List[R]{id: id, singular: singular, plural: plural, load: load, group: -1, noColumns: len(cols) < 3}
	l.table = table.New(id+"_table", key, cols...).Multi().Menu(l.menu).
		OnActivate(func(w *gg.Window, r R) {
			switch {
			case l.openDo != nil:
				l.openDo(w, r)
			case l.editDo != nil || l.edit != nil:
				l.StartEdit(w, r)
			}
		})
	return l
}

// Query is what the search and the filters of a [List.Paged] list ask for.
type Query struct {
	Text string
	// Filters are the chosen values by the id given to [List.FilterBy].
	Filters map[string][]string
}

// Any reports whether it asks for less than everything.
func (q Query) Any() bool { return q.Text != "" || len(q.Filters) > 0 }

// Paged is for records there may be any number of: the list shows one page of
// them, in the order they come. page returns the load of the page to show for
// q; it is asked on the frame thread before each load, with fresh set once q
// is another one. The page has its own way to turn, see [List.Turn].
func (l *List[R]) Paged(page func(q Query, fresh bool) func(context.Context) ([]R, error)) *List[R] {
	l.page = page
	l.table.Ordered()
	return l
}

// Turn loads another page of a [List.Paged] list and shows it from its top.
func (l *List[R]) Turn(w *gg.Window) {
	l.table.Select()
	l.table.Top()
	l.Reload(w)
}

// Loading reports whether a load is under way.
func (l *List[R]) Loading() bool { return l.loading }

func (l *List[R]) query() Query {
	q := Query{Text: strings.TrimSpace(l.search), Filters: map[string][]string{}}
	for _, f := range l.filters {
		if len(f.values) > 0 {
			q.Filters[strings.TrimPrefix(f.id, l.id+"_")] = slices.Clone(f.values)
		}
	}
	return q
}

// nextPage is the load of a [List.Paged] list; the one before it ends.
func (l *List[R]) nextPage() func(context.Context) ([]R, error) {
	q := l.query()
	now := fmt.Sprint(q)
	load := l.page(q, now != l.asked)
	l.asked = now
	if l.stop != nil {
		l.stop()
	}
	over, stop := context.WithCancel(context.Background())
	l.stop = stop
	return func(ctx context.Context) ([]R, error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(over, cancel)()
		if q.Text != "" {
			// one is still typing
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(typing):
			}
		}
		return load(ctx)
	}
}

// Create adds a button that opens fn's editor for a new record.
func (l *List[R]) Create(fn func() *Editor) *List[R] { l.create = fn; return l }

// CreateWith adds a Create button that runs fn, e.g. to open an own page.
func (l *List[R]) CreateWith(fn func(*gg.Window)) *List[R] { l.createDo = fn; return l }

// CreateLabel is the text of the Create button, such as "Add account".
func (l *List[R]) CreateLabel(s string) *List[R] { l.createLabel = s; return l }

// Edit adds a button and Enter to open fn's editor for one record.
func (l *List[R]) Edit(fn func(R) *Editor) *List[R] { l.edit = fn; return l }

// Hold reserves a record for an editor and returns it as it is now, with
// what ends the reservation; it also ends when ctx is done.
type Hold[R any] func(ctx context.Context, r R) (now R, release func(), err error)

// Hold reserves the record with fn before the editor of [List.Edit] opens,
// until it closes. If that fails, the error shows instead of the editor.
func (l *List[R]) Hold(fn Hold[R]) *List[R] { l.hold = fn; return l }

// EditWith is [List.Edit] with an own page instead of the editor.
func (l *List[R]) EditWith(fn func(*gg.Window, R)) *List[R] { l.editDo = fn; return l }

// Open runs fn on Enter and a click on a row, instead of editing or showing the
// details of [List.Detail].
func (l *List[R]) Open(fn func(*gg.Window, R)) *List[R] { l.openDo = fn; return l }

// Duplicate adds a button that opens fn's editor for a new record from one.
func (l *List[R]) Duplicate(fn func(R) *Editor) *List[R] { l.duplicate = fn; return l }

// Delete adds a button that deletes the selected records with fn, after asking.
func (l *List[R]) Delete(fn func(context.Context, []R) error) *List[R] { l.del = fn; return l }

// ConfirmDelete replaces the question before a [List.Delete], to say what else
// goes with the records.
func (l *List[R]) ConfirmDelete(question func([]R) string) *List[R] { l.question = question; return l }

// Action adds an own action.
func (l *List[R]) Action(a Action[R]) *List[R] { l.actions = append(l.actions, a); return l }

// Filter adds a choice that shows only the records keep accepts. All of them
// are in one filter, see [ShowID].
func (l *List[R]) Filter(label string, keep func(R) bool) *List[R] {
	l.toggles, l.keeps = append(l.toggles, label), append(l.keeps, keep)
	return l
}

// FilterBy adds a filter called label, whose ID is that of the list, "_" and
// id. It shows only the records keep accepts for the values chosen from
// options.
func (l *List[R]) FilterBy(id, icon, label string, options func() []stage.Option, keep func(r R, values []string) bool) *List[R] {
	l.filters = append(l.filters, &filter[R]{id: l.id + "_" + id, icon: icon, label: label, options: options, keep: keep})
	return l
}

// SetFilter chooses the values of the [List.FilterBy] called id.
func (l *List[R]) SetFilter(id string, values ...string) {
	for _, f := range l.filters {
		if f.id == l.id+"_"+id {
			f.values = values
		}
	}
	l.apply()
}

// Place chooses the filters of p, resets the others, and selects its record
// or starts to add one.
func (l *List[R]) Place(w *gg.Window, p kit.Place) {
	l.clear(w)
	for id, values := range p.Filters {
		l.SetFilter(id, values...)
	}
	if p.Key != "" {
		l.table.Select(p.Key)
	}
	if p.New && l.creates() {
		l.startCreate(w)
	}
}

// Groupings offers the groupings with the look of the list, besides none.
func (l *List[R]) Groupings(gs ...table.Grouping[R]) *List[R] {
	l.groupings = append(l.groupings, gs...)
	return l
}

// Blank is shown while there are no records at all.
func (l *List[R]) Blank(b Blank) *List[R] { l.blank = b; return l }

// Detail shows fn's view of the record one clicked or the only selected one
// beside the table, which else has all the room. Where there is no room for both, a click shows it instead
// of the table.
func (l *List[R]) Detail(fn func(s *stage.Stage, r R, width float32) gg.View) *List[R] {
	l.detail = fn
	return l
}

// beside reports whether the details fit beside the table.
func (l *List[R]) beside(room float32) bool {
	return l.detail != nil && room >= detailLeast+detailGap+tableLeast
}

// Headed leaves the buttons that need no selection to the header of the
// page, which shows [List.Actions].
func (l *List[R]) Headed() *List[R] { l.headed = true; return l }

// OwnOptions leaves the shortcut [kit.Options] to the page.
func (l *List[R]) OwnOptions() *List[R] { l.ownOptions = true; return l }

// SearchID is the ID of the search field of the list with the ID id, like the
// functions below.
func SearchID(id string) string { return id + "_search" }

// BackID is the ID of the way from the details to the table, where only one of
// them fits.
func BackID(id string) string { return id + "_back" }

// CloseID is the ID of the button that closes the details beside the table.
func CloseID(id string) string { return id + "_close" }

// FilterID is the ID of the button with all filters.
func FilterID(id string) string { return id + "_filters" }

// DisplayID is the ID of the button for grouping, order and columns.
func DisplayID(id string) string { return id + "_display" }

// ShowID is the ID of the filter of the [List.Filter]s.
func ShowID(id string) string { return id + "_show" }

// GroupID is the ID of the grouping in what [DisplayID] opens.
func GroupID(id string) string { return id + "_group" }

// MoreID is the ID of the menu with the actions that have no button.
func MoreID(id string) string { return id + "_more" }

// ClearID is the ID of the button that ends the search and all filters.
func ClearID(id string) string { return id + "_clear" }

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

// All are the loaded records, whatever the filters show.
func (l *List[R]) All() []R { return l.all }

// Loaded reports whether the records are there or failed to load.
func (l *List[R]) Loaded() bool { return l.loaded }

// Reload loads the records again; the selection keeps those still there.
func (l *List[R]) Reload(w *gg.Window) {
	l.gen++
	gen := l.gen
	l.loading = true
	w.AnimationAdd(&gg.Animate{AnimID: l.id + "_patience", Delay: patience, Callback: func(*gg.Animate, *gg.Window) {
		l.slow = l.loading
	}})
	load := l.load
	if l.page != nil {
		load = l.nextPage()
	}
	kit.Load(w, load, func(_ *gg.Window, rs []R, err error) {
		if gen != l.gen {
			return
		}
		l.loading, l.slow, l.loaded, l.err = false, false, true, err
		if err == nil {
			l.all = rs
			if l.page == nil {
				l.table.Leave()
			}
			l.apply()
		}
	})
}

// apply hands the records the filters let through to the table.
func (l *List[R]) apply() {
	if l.page != nil {
		l.table.SetItems(l.all)
		return
	}
	shown := make([]R, 0, len(l.all))
outer:
	for _, r := range l.all {
		for i, keep := range l.keeps {
			if slices.Contains(l.on, strconv.Itoa(i)) && !keep(r) {
				continue outer
			}
		}
		for _, f := range l.filters {
			if len(f.values) > 0 && !f.keep(r, f.values) {
				continue outer
			}
		}
		shown = append(shown, r)
	}
	l.table.SetItems(shown)
}

// NoMatches is the card, room wide, of the list called id in place of its
// records when the search for query lets none through, or the filters do not,
// with a button that runs clear.
func NoMatches(s *stage.Stage, id string, room float32, query string, filtered bool, clear func(*gg.Window)) gg.ContainerCfg {
	title, hint, reset := i18n.T("gui.no_matches"), i18n.T("gui.crud.no_matches_hint"), i18n.T("gui.crud.clear_filters")
	query = strings.TrimSpace(query)
	if query != "" {
		title = i18n.T("gui.crud.no_matches_for", s.Short(query, 17, true, min(room-200, 240)))
	}
	switch {
	case !filtered:
		hint, reset = i18n.T("gui.crud.no_matches_search"), i18n.T("gui.crud.clear_search")
	case query == "":
		hint, reset = i18n.T("gui.crud.no_matches_filter"), i18n.T("gui.crud.clear_filter")
	}
	c := s.Card(room, s.Empty(room-2, s.NothingFound(id, query, min(288, room-48)), title, hint,
		s.Button(stage.Button{ID: ClearID(id), Label: reset, Do: clear})))
	// a low window has no room for all of it
	c.ID, c.Sizing = id+"_nothing", gg.FixedFill
	c.Scrollable, c.ScrollMode, c.ScrollbarCfgY = true, gg.ScrollVerticalOnly, s.Scrollbar()
	return c
}

// clear ends the search and all filters.
func (l *List[R]) clear(*gg.Window) {
	l.search, l.on = "", nil
	l.table.Search("")
	for _, f := range l.filters {
		f.values = nil
	}
	l.apply()
}

// Narrowed reports whether the search or a filter is on.
func (l *List[R]) Narrowed() bool {
	return l.search != "" || len(l.on) > 0 || slices.ContainsFunc(l.filters, func(f *filter[R]) bool { return len(f.values) > 0 })
}

// View is the page, as wide as [kit.Room]. The first view loads.
func (l *List[R]) View(w *gg.Window) gg.View {
	if !l.loaded && !l.loading {
		l.Reload(w)
	}
	if l.page != nil && l.loaded && fmt.Sprint(l.query()) != l.asked {
		l.Turn(w)
	}
	s, room := stage.New(w), kit.Room(w)
	if l.loaded && l.err == nil && len(l.all) == 0 && (l.page == nil || !l.loading && !l.Narrowed()) {
		return l.empty(s, room)
	}
	l.table.Details(l.detail != nil && l.openDo == nil)
	if r, ok := l.table.Opened(); ok && l.detail != nil && !l.beside(room) {
		l.back.Focus(w, BackID(l.id))
		return gg.Column(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFill, Spacing: gg.SpacingPx(gap), Content: []gg.View{
			s.Button(stage.Button{ID: BackID(l.id), Label: l.plural, Kind: stage.Quiet, Icon: stage.IconLeft, Do: l.closeDetail, OnEscape: l.closeDetail}), l.detail(s, r, room)}}))
	}
	l.back = kit.Focuser{}
	content := []gg.View{l.toolbar(s, room)}
	if l.err != nil {
		content = append(content, s.Banner(room, stage.ToneBad, stage.IconWarn, i18n.T("gui.crud.not_loaded", l.plural), l.err.Error(),
			s.Button(stage.Button{ID: l.id + "_retry", Label: i18n.T("gui.flow.retry"), Icon: stage.IconReload, Busy: l.loading, Do: l.Reload})))
	}
	switch {
	case !l.loaded:
		content = append(content, skeleton(s, room, l.slow))
	case l.err != nil && len(l.all) == 0:
	case len(l.table.Visible()) == 0 && l.page != nil && l.loading:
		content = append(content, skeleton(s, room, l.slow))
	case len(l.table.Visible()) == 0:
		c := NoMatches(s, l.id, room, l.search, len(l.on) > 0 || slices.ContainsFunc(l.filters, func(f *filter[R]) bool { return len(f.values) > 0 }), l.clear)
		content = append(content, gg.Column(c))
	default:
		content = append(content, l.body(w, s, room))
	}
	return gg.Column(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFill, Spacing: gg.SpacingPx(gap), Content: content}))
}

// DetailHead is the top of the details in a card with inner room: head is
// drawn in the width it gets, with a button that closes the details at its
// end. Where the details have the page for themselves they have [BackID].
func (l *List[R]) DetailHead(s *stage.Stage, width, inner float32, head func(inner float32) gg.View) gg.View {
	if !l.sided {
		return head(inner)
	}
	const tool = 24
	left := inner - tool - 8
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: inner, Sizing: gg.FixedFit, Spacing: gg.SpacingPx(8), VAlign: gg.VAlignTop, Content: []gg.View{
		gg.Column(stage.Bare(gg.ContainerCfg{Width: left, Sizing: gg.FixedFit, Content: []gg.View{head(left)}})),
		s.Tool(CloseID(l.id), stage.IconCross, i18n.T("crud.close"), l.closeDetail)}}))
}

// closeDetail shows the table alone again.
func (l *List[R]) closeDetail(w *gg.Window) {
	l.table.Close()
	if len(l.table.Selected()) == 1 {
		l.table.Select()
	}
	w.SetFocus(l.id + "_table")
	w.InvalidateLayout()
}

// body is the table, with the details of a record beside it.
func (l *List[R]) body(w *gg.Window, s *stage.Stage, room float32) gg.View {
	if !l.beside(room) {
		return l.table.View(w)
	}
	r, ok := l.table.Opened()
	if sel := l.table.Selected(); !ok && len(sel) == 1 {
		r, ok = sel[0], true
	}
	to := float32(0)
	if ok {
		to, l.last = 1, r
	}
	// the table makes room for the details, and takes it back
	p := stage.Move(w, l.id+":details", to, stage.Swift)
	if p <= 0 {
		return l.table.View(w)
	}
	wide := min(detailWidth, max(detailLeast, room-detailGap-tableRest))
	taken := float32(int((wide + detailGap) * p))
	list := kit.Within(w, room-taken, func() gg.View { return l.table.View(w) })
	l.sided = true
	side := l.detail(s, l.last, wide)
	l.sided = false
	if p < 1 {
		// what is not there yet is cut off, and nothing in it can be hit
		behind := stage.Bare(gg.ContainerCfg{Width: max(0, taken-detailGap), Sizing: gg.FixedFill, Radius: gg.NoRadius, Clip: true, Disabled: !ok, Content: []gg.View{side}})
		stage.Fade(&behind, p)
		side = gg.Row(behind)
	}
	return gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Sizing: gg.FixedFill, Spacing: gg.SpacingPx(min(detailGap, taken)), Content: []gg.View{list, side}}))
}

// skeleton stands in for the table while it loads; bars only if that is slow.
func skeleton(s *stage.Stage, width float32, bars bool) gg.View {
	var rows []gg.View
	if bars {
		for i := range 8 {
			bar := func(w float32) gg.View {
				return gg.Row(stage.Bare(gg.ContainerCfg{Width: w, Height: 10, Sizing: gg.FixedFixed, Color: s.Track, Radius: gg.RadiusPx(5)}))
			}
			rows = append(rows, gg.Row(stage.Bare(gg.ContainerCfg{Height: 44, Sizing: gg.FillFixed, Padding: gg.PadVH(0, 16), VAlign: gg.VAlignMiddle, Spacing: gg.SpacingPx(24),
				Content: []gg.View{bar(width * float32(20+i*7%13) / 100), stage.Gap(), bar(width / 6), bar(width / 10)}})), s.Line())
		}
	}
	c := s.Card(width, rows...)
	c.Sizing = gg.FixedFill
	return gg.Column(c)
}

func (l *List[R]) empty(s *stage.Stage, room float32) gg.View {
	picture := gg.View(stage.Row(0, 0))
	if l.blank.Picture != nil {
		picture = l.blank.Picture(s)
	}
	var buttons []gg.View
	if l.blank.Buttons != nil {
		buttons = l.blank.Buttons()
	}
	if !l.headed {
		buttons = append(buttons, l.free()...)
	} else if l.creates() {
		buttons = append(buttons, l.createButton(l.id+"_create_first"))
	}
	return s.Empty(room, picture, cmp.Or(l.blank.Title, i18n.T("gui.crud.none_yet", l.plural)), l.blank.Text, buttons...)
}

// pickers are the filters with something to choose.
func (l *List[R]) pickers() []stage.Picker {
	var out []stage.Picker
	if len(l.toggles) > 0 {
		p := stage.Picker{ID: ShowID(l.id), Label: i18n.T("gui.crud.show"), Icon: stage.IconEye, Values: l.on, Many: true, Pick: func(_ *gg.Window, vs []string) { l.on = vs; l.apply() }}
		for i, label := range l.toggles {
			p.Options = append(p.Options, stage.Option{Value: strconv.Itoa(i), Label: label})
		}
		out = append(out, p)
	}
	for _, f := range l.filters {
		if options := f.options(); len(options) > 0 {
			out = append(out, stage.Picker{ID: f.id, Label: f.label, Icon: f.icon, Options: options, Values: f.values, Many: true, SearchText: i18n.T("gui.search"), NoMatches: i18n.T("gui.no_matches"),
				Pick: func(_ *gg.Window, vs []string) { f.values = vs; l.apply() }})
		}
	}
	return out
}

// display is what changes how the records are shown.
func (l *List[R]) display() stage.Display {
	d := stage.Display{ResetLabel: i18n.T("gui.display_reset"), Reset: func(*gg.Window) { l.SetGroup(-1); l.table.ResetView() }}
	if len(l.groupings) > 0 {
		p := stage.Picker{ID: GroupID(l.id), Label: i18n.T("crud.group_by"), Values: []string{strconv.Itoa(l.group)}, Options: []stage.Option{{Value: "-1", Label: i18n.T("gui.ungrouped")}},
			Pick: func(_ *gg.Window, vs []string) {
				if i, err := strconv.Atoi(vs[0]); err == nil {
					l.SetGroup(i)
				}
			}}
		for i, g := range l.groupings {
			p.Options = append(p.Options, stage.Option{Value: strconv.Itoa(i), Label: g.Label})
		}
		d.Sections = append(d.Sections, p)
	}
	if l.page == nil {
		d.Sections = append(d.Sections, l.table.Sorting(i18n.T("gui.sort_by")))
	}
	if !l.noColumns {
		d.Sections = append(d.Sections, l.table.Columns(i18n.T("crud.columns")))
	}
	return d
}

// toolbar is a line with the search, how many records there are or what to do
// with the selected ones, and what changes the shown ones. The filters that
// are set have a second one.
func (l *List[R]) toolbar(s *stage.Stage, room float32) gg.View {
	set := func(_ *gg.Window, v string) {
		l.search = v
		if l.page == nil {
			l.table.Search(v)
		}
	}
	field := min(280, room*.3)
	keys := ""
	if !l.ownOptions {
		keys = kit.ShortcutOf(kit.Options)
	}
	tools := []gg.View{s.DisplayButton(DisplayID(l.id), i18n.T("gui.display"), keys, l.display)}
	left := room - field - 12 - 32 - 12
	if len(l.pickers()) > 0 {
		tools = append([]gg.View{s.FilterButton(FilterID(l.id), i18n.T("gui.filter"), l.pickers)}, tools...)
		left -= 40
	}
	if !l.headed {
		tools = append(tools, l.reloadButton())
		tools = append(tools, l.free()...)
		left -= 40
		if l.creates() {
			left -= s.ButtonWidth(cmp.Or(l.createLabel, i18n.T("crud.btn_create"))) + 32
		}
	}
	views := append([]gg.View{
		s.Input(stage.Input{ID: SearchID(l.id), Value: l.search, Placeholder: i18n.T("gui.search"), Label: i18n.T("gui.search"), Icon: stage.IconSearch, Width: field, Clear: true, Change: set,
			Enter: func(w *gg.Window) { stage.FocusOn(w, l.id+"_table") }, Escape: func(w *gg.Window) { set(w, "") }}),
		l.status(s, left), stage.Gap()}, tools...)
	bar := gg.View(gg.Row(stage.Bare(gg.ContainerCfg{Width: room, Height: 32, Sizing: gg.FixedFixed, Spacing: gg.SpacingPx(8), VAlign: gg.VAlignMiddle, Content: views})))
	clear := s.Button(stage.Button{ID: ClearID(l.id), Label: i18n.T("gui.crud.clear_filters"), Kind: stage.Link, Icon: stage.IconCross, Do: l.clear})
	if len(l.table.Visible()) == 0 {
		// the button is with the notice that nothing matches
		clear = stage.Row(0, 0)
	}
	return s.WithChips(l.id, room, bar, l.pickers, clear)
}

func (l *List[R]) reloadButton() gg.View {
	return kit.SymbolButton(l.id+"_reload", stage.IconReload, i18n.T("crud.reload"), l.Reload, kit.Shortcut(kit.Reload))
}

func (l *List[R]) creates() bool { return l.create != nil || l.createDo != nil }

func (l *List[R]) createButton(id string) gg.View {
	return kit.PrimaryButton(id, cmp.Or(l.createLabel, i18n.T("crud.btn_create")), l.startCreate, kit.Icon(stage.IconPlus), kit.Shortcut(kit.New))
}

func (l *List[R]) startCreate(w *gg.Window) {
	if l.createDo != nil {
		l.createDo(w)
		return
	}
	l.open(w, l.create())
}

// free are the buttons that need no selection, Create last.
func (l *List[R]) free() []gg.View {
	var views []gg.View
	for _, a := range l.actions {
		if a.Always {
			views = append(views, kit.Button(a.ID, a.Label, func(w *gg.Window) { l.run(w, a, l.table.Selected()) }, kit.Icon(a.Icon)))
		}
	}
	if l.creates() {
		views = append(views, l.createButton(l.id+"_create"))
	}
	return views
}

// Actions are the buttons for the header of a page that is a [List.Headed]
// list.
func (l *List[R]) Actions(*gg.Window) []gg.View {
	return append([]gg.View{l.reloadButton()}, l.free()...)
}

// run runs a on the selected records, if it fits them.
func (l *List[R]) run(w *gg.Window, a Action[R], rs []R) {
	switch {
	case !a.fits(rs):
	case a.Editor != nil:
		l.open(w, a.Editor(rs))
	default:
		a.Do(w, rs)
	}
}

// StartEdit opens the editor of r, like the button of [List.Edit].
func (l *List[R]) StartEdit(w *gg.Window, r R) {
	if l.editDo != nil {
		l.editDo(w, r)
		return
	}
	l.openEdit(w, r)
}

// menu is what one can do with the records rs, in the order of importance;
// Delete comes last.
func (l *List[R]) menu(rs []R) []stage.Item {
	entries := l.entries(rs)
	items := make([]stage.Item, len(entries))
	for i, e := range entries {
		items[i] = e.Item
	}
	return items
}

// entry is an entry of the menu of records with its shortcut, if it has one.
type entry struct {
	stage.Item
	key kit.Command
}

func (l *List[R]) entries(rs []R) []entry {
	var items []entry
	put := func(key kit.Command, it stage.Item) {
		if key != kit.NoCommand {
			it.Note = kit.ShortcutOf(key)
		}
		items = append(items, entry{it, key})
	}
	add := func(main bool) {
		for _, a := range l.actions {
			if !a.Always && a.Main == main && a.fits(rs) {
				put(a.Key, stage.Item{ID: a.ID, Icon: a.Icon, Label: a.Label, Danger: a.Danger, Line: a.Line, Do: func(w *gg.Window) { l.run(w, a, rs) }})
			}
		}
	}
	if l.openDo != nil && len(rs) == 1 {
		put(kit.NoCommand, stage.Item{ID: l.id + "_open", Icon: stage.IconArrow, Label: i18n.T("gui.crud.details"), Do: func(w *gg.Window) { l.openDo(w, rs[0]) }})
	}
	add(true)
	if (l.edit != nil || l.editDo != nil) && len(rs) == 1 {
		put(kit.Edit, stage.Item{ID: l.id + "_edit", Icon: stage.IconEdit, Label: i18n.T("crud.btn_edit"), Do: func(w *gg.Window) { l.StartEdit(w, rs[0]) }})
	}
	if l.duplicate != nil && len(rs) == 1 {
		put(kit.Duplicate, stage.Item{ID: l.id + "_duplicate", Icon: stage.IconCopy, Label: i18n.T("crud.btn_duplicate"), Do: func(w *gg.Window) { l.open(w, l.duplicate(rs[0])) }})
	}
	add(false)
	if l.del != nil && len(rs) > 0 {
		put(kit.Delete, stage.Item{ID: l.id + "_delete", Icon: stage.IconTrash, Label: i18n.T("crud.delete"), Danger: true, Line: len(items) > 0, Do: func(w *gg.Window) { l.confirmDelete(w, rs) }})
	}
	return items
}

// status is how many records there are or, in left, what to do with those
// that are selected.
func (l *List[R]) status(s *stage.Stage, left float32) gg.View {
	sel := l.table.Selected()
	if len(sel) > 0 {
		count := i18n.T("crud.selected_count", len(sel))
		left -= s.TextWidth(count, stage.SizeText, true) + 4 + 48
		return stage.Row(0, 8, append([]gg.View{stage.Row(0, 0), s.Text(count, s.Colors.Text, stage.SizeText, true),
			s.Button(stage.Button{ID: l.id + "_unselect", Label: i18n.T("gui.crud.unselect"), Kind: stage.Symbol, Icon: stage.IconCross, Do: func(*gg.Window) { l.table.Select() }})},
			l.buttons(s, l.menu(sel), left)...)...)
	}
	n, all := len(l.table.Visible()), len(l.all)
	text := i18n.T("gui.crud.count", n, l.name(n))
	switch {
	case l.slow:
		text = i18n.T("crud.loading", l.plural)
	case !l.loaded, l.page != nil:
		// how many there are of a paged list, only its source knows
		text = ""
	case l.Narrowed():
		text = i18n.T("gui.crud.count_of", n, all, l.name(all))
	}
	return stage.Row(0, 0, gg.Row(stage.Bare(gg.ContainerCfg{Width: 4})), s.Text(s.Short(text, stage.SizeText, false, left-4), s.Muted, stage.SizeText, false))
}

func (l *List[R]) name(n int) string {
	if n == 1 {
		return l.singular
	}
	return l.plural
}

// buttons are as many of items as fit left, the rest in a menu.
func (l *List[R]) buttons(s *stage.Stage, items []stage.Item, left float32) []gg.View {
	width := func(it stage.Item) float32 {
		w := s.ButtonWidth(it.Label) + 8
		if it.Icon != "" {
			w += 24
		}
		return w
	}
	more := s.ButtonWidth(i18n.T("gui.crud.more")) + 32
	n, used := 0, float32(0)
	for i, it := range items {
		used += width(it)
		rest := more
		if i == len(items)-1 {
			rest = 0
		}
		if i == maxButtons || used+rest > left {
			break
		}
		n++
	}
	// a menu for one entry is a detour
	if n == len(items)-1 && used <= left {
		n = len(items)
	}
	var views []gg.View
	for _, it := range items[:n] {
		views = append(views, s.Button(stage.Button{ID: it.ID, Label: it.Label, Icon: it.Icon, Danger: it.Danger, Do: it.Do}))
	}
	if n < len(items) {
		rest := slices.Clone(items[n:])
		rest[0].Line = false
		views = append(views, s.MenuButton(stage.Button{ID: MoreID(l.id), Label: i18n.T("gui.crud.more")}, rest))
	}
	return views
}

func (l *List[R]) confirmDelete(w *gg.Window, rs []R) {
	question := i18n.T("gui.confirm_delete", l.table.Name(rs[0]))
	if len(rs) > 1 {
		question = i18n.T("gui.confirm_delete_many", len(rs), l.plural)
	}
	if l.question != nil {
		question = l.question(rs)
	}
	kit.ConfirmDanger(w, i18n.T("crud.delete"), question, i18n.T("crud.delete"), func(w *gg.Window) {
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
		Title:      ed.e.Title,
		Width:      editorWidth,
		FocusID:    focus,
		CustomView: func(w *gg.Window) gg.View { return l.editorView(w, ed) },
		OnCancelNo: func(*gg.Window) { ed.closed = true; l.letGo() },
	}, func() bool { return !ed.saving && !ed.e.Form.Changed() })
}

func (l *List[R]) editorView(w *gg.Window, ed *editing) gg.View {
	s, room := stage.New(w), kit.Room(w)
	// the fields scroll, so the buttons stay in reach on small windows
	fields := kit.Within(w, room-kit.ScrollRoom, func() gg.View { return ed.e.Form.View(w) })
	content := []gg.View{kit.Scroll(w, l.id+"_editor", editorChrome, fields)}
	if ed.warning != "" {
		content = append(content, s.Banner(room, stage.ToneWarn, stage.IconWarn, ed.warning, ""))
	}
	if ed.err != "" {
		content = append(content, s.Banner(room, stage.ToneBad, stage.IconWarn, i18n.T("gui.crud.not_saved"), ed.err))
	}
	cancel := kit.Button(CancelID, i18n.T("crud.btn_cancel"), func(w *gg.Window) { ed.closed = true; l.letGo(); w.DialogDismiss() })
	save := kit.PrimaryButton(SaveID, cmp.Or(ed.e.SaveLabel, i18n.T("crud.btn_save")), func(w *gg.Window) { l.save(w, ed, false) }, kit.Spinning(ed.saving), kit.Saves())
	if ed.warning != "" {
		save = kit.PrimaryButton(SaveAnywayID, i18n.T("crud.btn_save_anyway"), func(w *gg.Window) { l.save(w, ed, true) }, kit.Spinning(ed.saving))
	}
	return kit.DialogBody(w, append(content, kit.Buttons(cancel, save))...)
}

// OpenEditor opens e in a dialog; the list loads again once it saved.
func (l *List[R]) OpenEditor(w *gg.Window, e *Editor) { l.open(w, e) }

func (l *List[R]) save(w *gg.Window, ed *editing, anyway bool) {
	if ed.closed || ed.saving {
		return
	}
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
