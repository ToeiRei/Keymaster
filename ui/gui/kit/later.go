// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file keeps what has to be said until nothing is in front any more.

package kit

import gg "github.com/go-gui-org/go-gui/gui"

const (
	waiting  = "kit.waiting"
	database = "kit.database"
)

// WhenFree does do, which opens a dialog, once no other dialog and no task
// covers the page: what someone types there is not lost for it.
func WhenFree(w *gg.Window, do func(*gg.Window)) {
	m := gg.StateMap[string, []func(*gg.Window)](w, waiting, 1)
	dos, _ := m.Get(waiting)
	m.Set(waiting, append(dos, do))
	w.InvalidateLayout()
}

// Waits tells whether something of [WhenFree] was not done yet.
func Waits(w *gg.Window) bool {
	m := gg.StateMapRead[string, []func(*gg.Window)](w, waiting)
	return m != nil && m.Contains(waiting)
}

// whatWaits does the first of what waits if it can.
func whatWaits(w *gg.Window) {
	if !Waits(w) || w.DialogIsVisible() || Covered(w) != nil {
		return
	}
	w.QueueCommand(func(w *gg.Window) {
		if !Waits(w) || w.DialogIsVisible() || Covered(w) != nil {
			return
		}
		m := gg.StateMap[string, []func(*gg.Window)](w, waiting, 1)
		dos, _ := m.Get(waiting)
		if len(dos) > 1 {
			m.Set(waiting, dos[1:])
		} else {
			m.Delete(waiting)
		}
		dos[0](w)
		w.InvalidateLayout()
	})
}

// UseDatabase tells the name of the database the pages work on now.
func UseDatabase(w *gg.Window, name string) {
	gg.StateMap[string, string](w, database, 1).Set(database, name)
}

// Database is that name. What takes long compares it with the one it began on.
func Database(w *gg.Window) string {
	if m := gg.StateMapRead[string, string](w, database); m != nil {
		name, _ := m.Get(database)
		return name
	}
	return ""
}
