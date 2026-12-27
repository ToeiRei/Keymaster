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
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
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
	tb.SortBy("port", true)
	// by text "222" would come before "2222"
	if got := names(tb.Visible()); !slices.Equal(got, []string{"beta", "gamma", "alpha"}) {
		t.Fatalf("order %v", got)
	}
}

func TestSearchIgnoresCaseAndFindsTags(t *testing.T) {
	tb := New("hosts", func(h host) string { return h.name },
		Column[host]{ID: "name", Text: func(h host) string { return h.name }},
		Column[host]{ID: "tags", Tags: func(h host) []Chip {
			if h.port == 22 {
				return []Chip{{"os:debian", "green"}, {"lab", "red"}}
			}
			return nil
		}})
	tb.SetItems([]host{{"Alpha", 22}, {"beta", 2222}, {"alphabet", 222}})
	tb.Search("ALPHA")
	if got := names(tb.Visible()); !slices.Equal(got, []string{"Alpha", "alphabet"}) {
		t.Fatalf("by name %v", got)
	}
	tb.Search("DEBIAN")
	if got := names(tb.Visible()); !slices.Equal(got, []string{"Alpha"}) {
		t.Fatalf("by tag %v", got)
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
	tb := hosts()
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

func TestFitFillsTheRoom(t *testing.T) {
	text := func(host) string { return "" }
	tb := New("t", func(h host) string { return h.name },
		Column[host]{ID: "a", Text: text, Width: 100},
		Column[host]{ID: "b", Text: text, Width: 200, Fill: true},
		Column[host]{ID: "c", Text: text, Width: 100, Rank: 1},
		Column[host]{ID: "d", Text: text, Width: 100, Rank: 2})
	fit := func(room float32) []slot { return tb.fit(room, func(c Column[host]) float32 { return c.Width }) }
	for _, c := range []struct {
		room float32
		want []slot
	}{
		{1000, []slot{{0, 100, false}, {1, 1000 - 300 - 3*between, false}, {2, 100, false}, {3, 100, false}}},
		// the highest rank goes first
		{500, []slot{{0, 100, false}, {1, 500 - 200 - 2*between, false}, {2, 100, false}}},
		{350, []slot{{0, 100, false}, {1, 350 - 100 - between, false}}},
		// what stays shrinks alike
		{166, []slot{{0, 50, false}, {1, 100, false}}},
	} {
		if got := fit(c.room); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.room, got, c.want)
		}
	}
	tb.hidden["b"] = true
	if got := fit(1000); got[0] != (slot{0, 1000 - 200 - 2*between, false}) {
		t.Errorf("without the filling column the first fills: %v", got)
	}
}

func TestFitTurnsTitlesIntoIcons(t *testing.T) {
	text := func(host) string { return "" }
	tb := New("t", func(h host) string { return h.name },
		Column[host]{ID: "name", Text: text, Width: 140},
		Column[host]{ID: "about", Text: text, Width: 200, Fill: true, Rank: 3},
		Column[host]{ID: "keys", Text: text, Width: 80, Rank: 1, Icon: stage.IconKey},
		Column[host]{ID: "rules", Text: text, Width: 80, Rank: 2, Icon: stage.IconRule})
	for _, c := range []struct {
		room float32
		want []slot
	}{
		{600, []slot{{0, 140, false}, {1, 600 - 300 - 3*between, false}, {2, 80, false}, {3, 80, false}}},
		// the icons give their room to the text, which then gives way
		{500, []slot{{0, 140, false}, {1, 500 - 200 - 3*between, false}, {2, iconWidth, true}, {3, iconWidth, true}}},
		{350, []slot{{0, 140, false}, {1, 350 - 200 - 3*between, false}, {2, iconWidth, true}, {3, iconWidth, true}}},
		// then the text goes, and the numbers stay
		{300, []slot{{0, 300 - 60 - 2*between, false}, {2, iconWidth, true}, {3, iconWidth, true}}},
	} {
		if got := tb.fit(c.room, func(c Column[host]) float32 { return c.Width }); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.room, got, c.want)
		}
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
	tb.refresh()
	ids := make([]string, len(tb.lines))
	for i, l := range tb.lines {
		ids[i] = strings.ReplaceAll(l.id(), rowSep, "/")
	}
	return ids
}

func TestGroupingShowsARecordInEachGroup(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"beta", 22}, {"alpha", 0}, {"gamma", 2222}})
	tb.GroupBy(&byPort)
	want := []string{"/22", "beta/22", "/2222", "gamma/2222", "/any", "beta/any", "gamma/any", "/none", "alpha/none"}
	if got := rowIDs(tb); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	if got := names(tb.Visible()); !slices.Equal(got, []string{"beta", "gamma", "alpha"}) {
		t.Fatalf("visible %v", got)
	}
	tb.toggleGroup([]GroupKey{{Text: "any"}})
	if got := rowIDs(tb); !slices.Equal(got, []string{"/22", "beta/22", "/2222", "gamma/2222", "/any", "/none", "alpha/none"}) {
		t.Fatalf("closed rows %v", got)
	}
	tb.GroupBy(nil)
	if got := rowIDs(tb); !slices.Equal(got, []string{"beta", "alpha", "gamma"}) {
		t.Fatalf("ungrouped rows %v", got)
	}
}

func TestNestedGroups(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"beta", 22}, {"gamma", 2222}})
	tb.GroupBy(&Grouping[host]{Levels: []string{"All", "Port"}, Paths: func(h host) [][]GroupKey {
		return [][]GroupKey{{{Text: "all"}, {Text: strconv.Itoa(h.port)}}}
	}})
	if got := rowIDs(tb); !slices.Equal(got, []string{"/all", "/all/22", "beta/all/22", "/all/2222", "gamma/all/2222"}) {
		t.Fatalf("rows %v", got)
	}
	tb.toggleGroup([]GroupKey{{Text: "all"}})
	if got := rowIDs(tb); !slices.Equal(got, []string{"/all"}) {
		t.Fatalf("closed rows %v", got)
	}
}

func TestGroupedSelectionFollowsTheRecord(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"beta", 22}, {"gamma", 2222}})
	tb.GroupBy(&byPort)
	w := kittest.Window(t, nil, tb.View)
	w.TestRender(nil)
	// beta in the group "any"; its other line shows as selected too
	kittest.Click(t, w, RowID(slices.Index(rowIDs(tb), "beta/any")))
	if got := names(tb.Selected()); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("selected %v", got)
	}
	w.TestRender(nil)
	kittest.Click(t, w, RowID(slices.Index(rowIDs(tb), "beta/22"))+"_check")
	if got := tb.Selected(); len(got) != 0 {
		t.Fatalf("still selected %v", got)
	}
}

func TestKeysMoveAndSelect(t *testing.T) {
	tb := hosts()
	var opened string
	tb.OnActivate(func(_ *gg.Window, h host) { opened = h.name })
	tb.SetItems([]host{{"alpha", 22}, {"beta", 22}, {"gamma", 22}})
	w := kittest.Window(t, nil, tb.View)
	w.TestRender(nil)
	kittest.Key(t, w, "hosts", gg.KeyDown)
	kittest.Key(t, w, "hosts", gg.KeyDown)
	kittest.Key(t, w, "hosts", gg.KeyEnter)
	if opened != "beta" || !slices.Equal(names(tb.Selected()), []string{"beta"}) {
		t.Fatalf("opened %q, selected %v", opened, names(tb.Selected()))
	}
	if err := w.TestKey(kittest.ID(t, w, "hosts"), gg.KeyDown, gg.ModShift); err != nil {
		t.Fatal(err)
	}
	if got := names(tb.Selected()); !slices.Equal(got, []string{"beta", "gamma"}) {
		t.Fatalf("extended to %v", got)
	}
	kittest.Key(t, w, "hosts", gg.KeyEscape)
	if len(tb.Selected()) != 0 {
		t.Fatal("Escape kept the selection")
	}
}

func TestMenuOfARow(t *testing.T) {
	tb := hosts()
	var got []string
	tb.Menu(func(hs []host) []stage.Item {
		return []stage.Item{{ID: "ping", Label: "Ping", Do: func(*gg.Window) { got = names(hs) }}}
	})
	tb.SetItems([]host{{"alpha", 22}, {"beta", 22}})
	w := kittest.Window(t, nil, tb.View)
	w.TestRender(nil)
	kittest.Click(t, w, RowID(1)+"_more")
	w.TestRender(nil)
	if path := w.FocusID(); !stage.MenuFrom(w, path) {
		t.Errorf("the menu of %s is not from its button", path)
	}
	kittest.Click(t, w, "ping")
	if !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("menu ran on %v", got)
	}
	if len(tb.Selected()) != 0 {
		t.Fatalf("opening the menu selected %v", names(tb.Selected()))
	}
	// one of a selection has the menu for all of it
	tb.Select("alpha", "beta")
	kittest.Click(t, w, RowID(0)+"_more")
	kittest.Click(t, w, "ping")
	if !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("menu ran on %v, not on the selection", got)
	}
}

// Nobody has to aim at the dots: the whole end of the row is their button, and
// the row does not light up with it.
func TestTheEndOfARowIsItsMenu(t *testing.T) {
	tb := hosts()
	tb.Menu(func([]host) []stage.Item { return []stage.Item{{ID: "ping", Label: "Ping"}} })
	tb.SetItems([]host{{"alpha", 22}, {"beta", 22}})
	w := kittest.Window(t, nil, tb.View)
	w.TestRender(nil)
	find := func(id string) *gg.Layout {
		l, ok := w.TestRender(nil).FindByID(kittest.ID(t, w, id))
		if !ok {
			t.Fatal("no " + id)
		}
		return l
	}
	zone, row := find(RowID(1)+"_more").Shape, find(RowID(1)).Shape
	if zone.X+zone.Width != row.X+row.Width || zone.Height < row.Height-1 {
		t.Fatalf("the menu has %v+%v by %v of a row to %v by %v", zone.X, zone.Width, zone.Height, row.X+row.Width, row.Height)
	}
	plain := row.Color
	w.EventFn(&gg.Event{Type: gg.EventMouseMove, MouseX: zone.X + zone.Width - 2, MouseY: zone.Y + 3})
	w.TestRender(nil)
	if c := find(RowID(1) + "_more").Children[0].Shape.Color; c.A == 0 {
		t.Error("the button does not light up at the edge of its place")
	}
	if c := find(RowID(1)).Shape.Color; c != plain {
		t.Error("the row lights up as well")
	}
}

func TestHiddenColumns(t *testing.T) {
	tb := hosts()
	tb.SetItems([]host{{"alpha", 4711}})
	w := kittest.Window(t, nil, tb.View)
	if !strings.Contains(kittest.Texts(w), "4711") {
		t.Fatal("no port")
	}
	tb.Columns("Columns").Pick(w, nil)
	if strings.Contains(kittest.Texts(w), "4711") {
		t.Fatal("hidden column shown")
	}
}

func TestAClickOpensAndTheFirstColumnSelects(t *testing.T) {
	tb := hosts()
	var opened []string
	tb.OnActivate(func(_ *gg.Window, h host) { opened = append(opened, h.name) })
	tb.SetItems([]host{{"alpha", 22}, {"beta", 22}})
	w := kittest.Window(t, nil, tb.View)
	w.TestRender(nil)
	kittest.Click(t, w, RowID(1))
	if !slices.Equal(opened, []string{"beta"}) || len(tb.Selected()) != 0 {
		t.Fatalf("opened %v, selected %v", opened, names(tb.Selected()))
	}
	// anywhere in the column, also above and below the box
	l, ok := w.TestRender(nil).FindByID(kittest.ID(t, w, RowID(0)+"_check"))
	if !ok {
		t.Fatal("no column to select in")
	}
	at := func(x, y float32) {
		w.EventFn(&gg.Event{Type: gg.EventMouseDown, MouseX: x, MouseY: y})
		w.EventFn(&gg.Event{Type: gg.EventMouseUp, MouseX: x, MouseY: y})
		w.TestRender(nil)
	}
	s := *l.Shape
	at(s.X+s.Width-2, s.Y+2)
	if !slices.Equal(names(tb.Selected()), []string{"alpha"}) {
		t.Fatalf("selected %v", names(tb.Selected()))
	}
	at(s.X+s.Width/2, s.Y+s.Height-2)
	if len(tb.Selected()) != 0 || len(opened) != 1 {
		t.Fatalf("selected %v, opened %v", names(tb.Selected()), opened)
	}
}
