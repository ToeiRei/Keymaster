// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package table

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/datagrid"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

type host struct {
	name string
	port int
}

func hosts() *Table[host] {
	return New("hosts", func(h host) string { return h.name },
		Column[host]{ID: "name", Title: "Name", Text: func(h host) string { return h.name }},
		Column[host]{ID: "port", Title: "Port", Text: func(h host) string { return strconv.Itoa(h.port) },
			Compare: func(a, b host) int { return cmp.Compare(a.port, b.port) }},
	).Multi()
}

func names(hs []host) []string {
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = h.name
	}
	return out
}

func TestSortUsesCompare(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"alpha", 22}, {"beta", 2222}, {"gamma", 222}})
	tb.query, tb.stale = datagrid.GridQueryState{Sorts: []datagrid.GridSort{{"port", datagrid.GridSortDesc}}}, true
	// by text "222" would come before "2222"
	if got := names(tb.Visible()); !slices.Equal(got, []string{"beta", "gamma", "alpha"}) {
		t.Fatalf("order %v", got)
	}
}

func TestFiltersIgnoreCase(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"Alpha", 22}, {"beta", 2222}, {"alphabet", 222}})
	tb.query, tb.stale = datagrid.GridQueryState{QuickFilter: "ALPHA"}, true
	if got := names(tb.Visible()); !slices.Equal(got, []string{"Alpha", "alphabet"}) {
		t.Fatalf("quick filter %v", got)
	}
	tb.query, tb.stale = datagrid.GridQueryState{Filters: []datagrid.GridFilter{{"port", "starts_with", "222"}}}, true
	if got := names(tb.Visible()); !slices.Equal(got, []string{"beta", "alphabet"}) {
		t.Fatalf("column filter %v", got)
	}
}

func TestSetItemsKeepsSelectionOfThoseLeft(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"alpha", 22}, {"beta", 22}})
	tb.Select("alpha", "beta")
	tb.SetItems([]host{{"beta", 22}, {"gamma", 22}})
	if got := names(tb.Selected()); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("selected %v", got)
	}
}

func TestViewRendersRows(t *testing.T) {
	tb := hosts().QuickFilter("search…")
	tb.SetItems([]host{{"alpha", 22}, {"beta", 2222}})
	w := kittest.Window(t, nil, tb.View)
	if s := kittest.Texts(w); !containsAll(s, "Name", "alpha", "beta", "2222") {
		t.Fatalf("texts:\n%s", s)
	}
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

func TestFitFillsTheGrid(t *testing.T) {
	text := func(host) string { return "" }
	tb := New("t", func(h host) string { return h.name },
		Column[host]{ID: "a", Text: text, Width: 100},
		Column[host]{ID: "b", Text: text, Fill: true},
		Column[host]{ID: "c", Text: text, Width: 50})
	widths := func() []float32 {
		cols := []datagrid.GridColumnCfg{{ID: "a"}, {ID: "b"}, {ID: "c"}}
		cols[0].Width = gg.SomeF(100)
		cols[2].Width = gg.SomeF(50)
		tb.fit(cols, 0)
		out := make([]float32, len(cols))
		for i, c := range cols {
			if c.MinWidth.Get(-1) != c.Width.Get(-2) || c.MaxWidth.Get(-1) != c.Width.Get(-2) {
				t.Fatalf("column %s not pinned", c.ID)
			}
			out[i] = c.Width.Get(0)
		}
		return out
	}
	tb.width = 1000
	if got, want := widths(), []float32{100, 1000 - slack - 150, 50}; !slices.Equal(got, want) {
		t.Fatalf("wide: %v, want %v", got, want)
	}
	// a little narrow: only the fill column gives
	tb.width = 230 + slack
	if got, want := widths(), []float32{100, 80, 50}; !slices.Equal(got, want) {
		t.Fatalf("a little narrow: %v, want %v", got, want)
	}
	// too narrow: then all shrink in proportion, none below minWidth
	tb.width = 200 + slack
	got := widths()
	if got[0] >= 100 || got[1] >= 120 || got[2] != 50 || got[0]+got[1] > 200 {
		t.Fatalf("narrow: %v", got)
	}
	// with the fill column hidden, the last visible one fills
	tb.width, tb.hidden = 1000, map[string]bool{"b": true}
	if got := widths(); got[2] != 1000-slack-100 {
		t.Fatalf("hidden fill: %v", got)
	}
}

// byPort groups hosts by their ports; port 0 means none, sorted last.
var byPort = Grouping[host]{Label: "Port", Levels: []string{"Port"}, Paths: func(h host) [][]GroupKey {
	if h.port == 0 {
		return [][]GroupKey{{{Text: "none", Last: true}}}
	}
	return [][]GroupKey{{{Text: strconv.Itoa(h.port)}}, {{Text: "any"}}}
}}

func rowIDs(tb *Table[host]) []string {
	ids := make([]string, len(tb.rows))
	for i, r := range tb.rows {
		ids[i] = strings.ReplaceAll(r.ID, rowSep, "/")
	}
	return ids
}

func TestGroupingShowsARecordInEachGroup(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"beta", 22}, {"alpha", 0}, {"gamma", 2222}})
	tb.GroupBy(&byPort)
	want := []string{"beta/22", "gamma/2222", "beta/any", "gamma/any", "alpha/none"}
	if got := rowIDs(tb.refreshed()); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	if got := names(tb.Visible()); !slices.Equal(got, []string{"beta", "gamma", "alpha"}) {
		t.Fatalf("visible %v", got)
	}
	tb.GroupBy(nil)
	if got := rowIDs(tb.refreshed()); !slices.Equal(got, []string{"beta", "alpha", "gamma"}) {
		t.Fatalf("ungrouped rows %v", got)
	}
}

func TestGroupedSelectionFollowsTheRecord(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"beta", 22}, {"gamma", 2222}})
	tb.GroupBy(&byPort)
	tb.refresh()
	prev := tb.selection()
	next := datagrid.GridSelection{SelectedRowIDs: map[string]bool{"beta" + rowSep + "any": true}}
	tb.changeSelection(prev, next)
	if got := names(tb.Selected()); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("selected %v", got)
	}
	// both rows of beta show as selected
	if s := tb.selection(); !s.SelectedRowIDs["beta"+rowSep+"22"] || len(s.SelectedRowIDs) != 2 {
		t.Fatalf("grid selection %v", s.SelectedRowIDs)
	}
	// unselecting one of its rows unselects the record
	prev = tb.selection()
	next = datagrid.GridSelection{SelectedRowIDs: map[string]bool{"beta" + rowSep + "22": true}}
	tb.changeSelection(prev, next)
	if got := tb.Selected(); len(got) != 0 {
		t.Fatalf("still selected %v", got)
	}
}

func TestGroupedViewShowsHeaders(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"beta", 22}, {"alpha", 0}})
	tb.GroupBy(&byPort)
	w := kittest.Window(t, nil, tb.View)
	if s := kittest.Texts(w); !containsAll(s, "Port: 22", "Port: none", "beta", "alpha") {
		t.Fatalf("texts:\n%s", s)
	}
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
}

// refreshed is the table after a refresh, for tests.
func (t *Table[R]) refreshed() *Table[R] { t.refresh(); return t }

func TestLooksFormatTheirCells(t *testing.T) {
	tb := New("hosts", func(h host) string { return h.name },
		Column[host]{ID: "name", Text: func(h host) string { return h.name }, Look: func(h host) Look {
			if h.port == 22 {
				return Look{Color: "red"}
			}
			return Look{Tone: kit.ToneBad}
		}},
		Column[host]{ID: "port", Text: func(h host) string { return strconv.Itoa(h.port) }})
	tb.SetItems([]host{{"alpha", 22}, {"beta", 2222}})
	tb.Visible()
	red, _ := kit.Hue("red")
	if f := tb.cellFormat(tb.rows[0], 0, datagrid.GridColumnCfg{ID: "name"}, "", nil); f.HasBGColor || f.TextColor != red || !f.HasTextColor {
		t.Fatalf("colored cell %+v", f)
	}
	if f := tb.cellFormat(tb.rows[1], 0, datagrid.GridColumnCfg{ID: "name"}, "", nil); f.HasBGColor || !f.HasTextColor {
		t.Fatalf("tone cell %+v", f)
	}
	if f := tb.cellFormat(tb.rows[0], 1, datagrid.GridColumnCfg{ID: "port"}, "", nil); f != (datagrid.GridCellFormat{}) {
		t.Fatalf("plain cell %+v", f)
	}
}

func TestChipLinesOpenCloseAndHide(t *testing.T) {
	tb := hosts()
	if tb.detailView() != nil || tb.onToggleChips() != nil {
		t.Fatal("chip lines without chips")
	}
	tb.Chips(func(h host) []Chip {
		if h.port == 22 {
			return []Chip{{"ssh", "green"}}
		}
		return nil
	})
	tb.SetItems([]host{{"alpha", 22}, {"beta", 2222}})
	tb.Visible()
	alpha := tb.rows[slices.IndexFunc(tb.rows, func(r datagrid.GridRow) bool { return tb.keyOf[r.ID] == "alpha" })].ID
	if got := tb.expanded(); len(got) != 1 || !got[alpha] {
		t.Fatalf("open lines %v, want only alpha", got)
	}
	// the arrow closes alpha's line, and it stays closed after a reload
	tb.toggleChips(map[string]bool{}, gg.EventCtx{})
	tb.SetItems([]host{{"alpha", 22}, {"beta", 2222}})
	tb.Visible()
	if got := tb.expanded(); len(got) != 0 {
		t.Fatalf("closed line open again: %v", got)
	}
	tb.toggleChips(map[string]bool{alpha: true}, gg.EventCtx{})
	if !tb.expanded()[alpha] {
		t.Fatal("line did not open again")
	}
	tb.ShowChips(false)
	if tb.ChipsShown() || tb.detailView() != nil || tb.onToggleChips() != nil {
		t.Fatal("hidden chip lines still drawn")
	}
}

func TestQuickFilterFindsChips(t *testing.T) {
	tb := hosts().Chips(func(h host) []Chip {
		if h.port == 22 {
			return []Chip{{"os:debian", "green"}, {"lab", "red"}}
		}
		return nil
	})
	tb.SetItems([]host{{"alpha", 22}, {"beta", 2222}})
	tb.query, tb.stale = datagrid.GridQueryState{QuickFilter: "DEBIAN"}, true
	if got := names(tb.Visible()); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf("filtered by chip: %v", got)
	}
}
