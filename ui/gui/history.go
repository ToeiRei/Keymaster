// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file remembers which pages were visited so that one can go back and
// forward between them.

package gui

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// spot is where one is: a page and what it shows, see [kit.Traced].
type spot struct{ page, what string }

// history is where one was, the last at the end, and where one went back from.
type history struct {
	at          spot
	past, ahead []spot
}

// historyMost is how many spots are kept.
const historyMost = 100

func (a *app) here() spot {
	s := spot{page: a.page}
	if t, ok := a.pages[a.page].(kit.Traced); ok {
		s.what = t.Trace()
	}
	return s
}

// track, called each frame, keeps where one was when that has changed,
// however one got away from there.
func (a *app) track() {
	h, now := &a.history, a.here()
	if now == h.at {
		return
	}
	if h.at.page != "" {
		h.past, h.ahead = append(h.past, h.at), nil
		h.past = h.past[max(0, len(h.past)-historyMost):]
	}
	h.at = now
}

// back and forward go one step and report whether there was one.
func (a *app) back(w *gg.Window) bool { return a.travel(w, &a.history.past, &a.history.ahead) }

func (a *app) forward(w *gg.Window) bool { return a.travel(w, &a.history.ahead, &a.history.past) }

func (a *app) travel(w *gg.Window, from, to *[]spot) bool {
	a.track()
	start := a.here()
	// what is gone since shows the same as before and is passed over
	for len(*from) > 0 && a.here() == start {
		next := (*from)[len(*from)-1]
		*from = (*from)[:len(*from)-1]
		a.show(w, next.page)
		if t, ok := a.pages[a.page].(kit.Traced); ok {
			t.Retrace(w, next.what)
		}
	}
	if a.here() == start {
		return false
	}
	*to = append(*to, start)
	a.history.at = a.here()
	w.InvalidateLayout()
	return true
}
