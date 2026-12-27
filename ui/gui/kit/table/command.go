// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file handles keyboard shortcut commands for tables, such as moving,
// selecting and sorting.

package table

import (
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// how far the keys go that move by more than a line
const (
	aPage    = 10
	halfPage = aPage / 2
)

// Command does what a shortcut asks of a table that is shown, and gives it the
// focus; it reports whether it knows c.
func (t *Table[R]) Command(w *gg.Window, c kit.Command) bool {
	path := stage.PathOf(w, t.id)
	if path == "" {
		return false
	}
	at := t.at(t.active)
	last := len(t.lines) - 1
	to := map[kit.Command]int{kit.Down: at + 1, kit.Up: at - 1, kit.PageDown: at + aPage, kit.PageUp: at - aPage,
		kit.HalfDown: at + halfPage, kit.HalfUp: at - halfPage, kit.First: 0, kit.Last: last}
	if i, ok := to[c]; ok {
		stage.FocusOn(w, t.id)
		if last >= 0 {
			t.moveTo(w, path, i, false)
		}
		return true
	}
	switch c {
	case kit.SelectAll:
		if !t.multi {
			return false
		}
		stage.FocusOn(w, t.id)
		t.selectAll(w)
	case kit.SortNext, kit.SortNextDown:
		t.sortNext(c == kit.SortNextDown)
	case kit.Menu:
		return t.menuHere(w, path)
	default:
		return false
	}
	return true
}

// moveTo puts the cursor on line to, or the nearest there is; with extend it
// selects up to it.
func (t *Table[R]) moveTo(w *gg.Window, path string, to int, extend bool) {
	to = max(0, min(to, len(t.lines)-1))
	if t.lines[to].group && !extend {
		t.active = t.lines[to].id()
	} else {
		t.pick(w, to, false, extend)
	}
	w.ScrollIndexIntoView(path+":"+rowsID, to)
}

func (t *Table[R]) selectAll(w *gg.Window) {
	for _, r := range t.visible {
		t.selected[t.key(r)] = true
	}
	t.changed(w)
}

// sortNext sorts like the terminal interface: a column sorted the other way
// turns, else the next shown one is sorted; after the last comes the order of
// the items.
func (t *Table[R]) sortNext(desc bool) {
	if t.ordered {
		return
	}
	cols := slices.DeleteFunc(slices.Clone(t.cols), func(c Column[R]) bool { return t.hidden[c.ID] })
	i := slices.IndexFunc(cols, func(c Column[R]) bool { return c.ID == t.sortBy })
	switch {
	case i >= 0 && t.desc != desc:
		t.SortBy(t.sortBy, desc)
	case i+1 < len(cols):
		t.SortBy(cols[i+1].ID, desc)
	default:
		t.SortBy("", false)
	}
}

// menuHere opens the menu of the line with the cursor, else that of the first
// selected or opened record.
func (t *Table[R]) menuHere(w *gg.Window, path string) bool {
	if t.menu == nil {
		return false
	}
	i := t.at(t.active)
	if i < 0 || t.lines[i].group {
		i = slices.IndexFunc(t.lines, func(l line[R]) bool { return !l.group && (t.selected[l.key] || t.opened == l.key) })
	}
	if i < 0 {
		return false
	}
	spot, ok := stage.SpotIn(w, stage.PathOf(w, item[R]{line: t.lines[i], at: i}.rowID()+"_more"), menuWidth, t.height(t.lines[i]))
	if !ok {
		// it is scrolled out of sight: its menu opens at the top of the table
		w.ScrollIndexIntoView(path+":"+rowsID, i)
		spot, _ = stage.SpotIn(w, path, 24, headHeight)
	}
	t.openMenu(w, path, i, spot.Middle(24))
	return true
}
