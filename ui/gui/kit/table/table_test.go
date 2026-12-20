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

func TestStretchFillsTheGrid(t *testing.T) {
	text := func(host) string { return "" }
	tb := New("t", func(h host) string { return h.name },
		Column[host]{ID: "a", Text: text, Width: 100},
		Column[host]{ID: "b", Text: text, Fill: true},
		Column[host]{ID: "c", Text: text, Width: 50})
	cfg := func() []datagrid.GridColumnCfg {
		cols := []datagrid.GridColumnCfg{{ID: "a"}, {ID: "b"}, {ID: "c"}}
		cols[0].Width = gg.SomeF(100)
		cols[2].Width = gg.SomeF(50)
		tb.stretch(cols)
		return cols
	}
	if cols := cfg(); cols[1].Width.IsSet() {
		t.Fatal("stretched before the width is known")
	}
	tb.width = 1000
	b := cfg()[1]
	if want := float32(1000 - 150 - slack); b.Width.Get(0) != want || b.MinWidth.Get(0) != want || b.MaxWidth.Get(0) != want {
		t.Fatalf("fill column %v/%v/%v, want %v", b.Width.Get(0), b.MinWidth.Get(0), b.MaxWidth.Get(0), want)
	}
	tb.width = 100
	if b := cfg()[1]; b.Width.Get(0) != defaultWidth {
		t.Fatalf("narrow grid: fill column %v, want its default", b.Width.Get(0))
	}
}
