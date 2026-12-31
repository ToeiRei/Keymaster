// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file defines how to go from one page to another and show something
// there.

package kit

import (
	gg "github.com/go-gui-org/go-gui/gui"
)

// Place is somewhere in the app to go to: a page and, if set, what it should
// show there. What a page has no use for it ignores.
type Place struct {
	// Page is the page's ID, as in the navigation.
	Page string
	// Filters are the values to choose by the IDs of the page's filters,
	// such as "tag" or "state"; all others are reset.
	Filters map[string][]string
	// Key selects one record, New starts to add one.
	Key string
	New bool
}

// Placed is a page that takes a [Place] when one goes to it.
type Placed interface {
	Place(w *gg.Window, p Place)
}

// Backed is a page that can show something of its own below it, such as the
// details of a record, with its own header; Header is nil while it does not.
type Backed interface {
	Header(w *gg.Window) gg.View
}

// Traced is a page that shows more than one thing one can go back to, such as
// the details of a record in place of the list.
type Traced interface {
	// Trace names what it shows, "" for the page as it opens.
	Trace() string
	// Retrace shows that again; what is gone since leaves the page as it opens.
	Retrace(w *gg.Window, what string)
}

const places = "kit.places"

// OnGoTo sets what [GoTo] does; the window's main view calls it each frame.
func OnGoTo(w *gg.Window, fn func(*gg.Window, Place)) {
	gg.StateMap[string, func(*gg.Window, Place)](w, places, 1).Set(places, fn)
}

// GoTo shows another page, e.g. the accounts behind a number.
func GoTo(w *gg.Window, p Place) {
	if m := gg.StateMapRead[string, func(*gg.Window, Place)](w, places); m != nil {
		if fn, ok := m.Get(places); ok {
			fn(w, p)
		}
	}
}
