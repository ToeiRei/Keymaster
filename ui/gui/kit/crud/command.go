// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file handles keyboard shortcut commands for the generic list pages.

package crud

import (
	"slices"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// Command does what a shortcut asks of the list and reports whether it knows
// c. What needs records takes the selected ones, or the one whose details show.
func (l *List[R]) Command(w *gg.Window, c kit.Command) bool {
	switch c {
	case kit.Reload:
		l.Reload(w)
		return true
	case kit.New:
		if !l.creates() {
			return false
		}
		l.startCreate(w)
		return true
	case kit.Search:
		return stage.FocusOn(w, SearchID(l.id))
	case kit.Options:
		return !l.ownOptions && stage.OpenDisplay(w, DisplayID(l.id), l.display)
	case kit.Edit, kit.Duplicate, kit.Delete, kit.Default:
		rs := l.table.Selected()
		if r, ok := l.table.Opened(); ok && len(rs) == 0 {
			rs = []R{r}
		}
		if len(rs) == 0 {
			return false
		}
		entries := l.entries(rs)
		i := slices.IndexFunc(entries, func(e entry) bool { return e.key == c })
		if i >= 0 {
			entries[i].Do(w)
		}
		return i >= 0
	}
	return l.table.Command(w, c)
}
