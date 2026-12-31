// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file remembers the size of the window and fits it to the screen at the
// next start.

package gui

import (
	"fmt"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// frame is how large the window is, in logical pixels, as the configuration
// has it: "1280x800", with " maximized" after it if it filled the screen. The
// size is then the one it goes back to.
type frame struct {
	width, height int
	maximized     bool
}

const (
	// all entries of the navigation fit without scrolling
	startWidth, startHeight = 1100, 603 + stage.TitleRoom
	// a window smaller than this is hard to find and to use; one larger than
	// any screen is a mistake in the configuration
	leastWidth, leastHeight = 640, 420
	mostSize                = 16384
	// settled is how long a size has to stay. The system tells only after its
	// animation that the window fills the screen.
	settled = 600 * time.Millisecond
)

func (f frame) String() string {
	s := fmt.Sprintf("%dx%d", f.width, f.height)
	if f.maximized {
		s += " maximized"
	}
	return s
}

// parseFrame reads what [frame.String] wrote. What makes no sense is as if
// there was nothing: ok is false and the window opens as it does at first.
func parseFrame(s string) (f frame, ok bool) {
	size, state, _ := strings.Cut(strings.TrimSpace(s), " ")
	if n, err := fmt.Sscanf(size, "%dx%d", &f.width, &f.height); n != 2 || err != nil ||
		f.width < 1 || f.height < 1 || f.width > mostSize || f.height > mostSize {
		return frame{width: startWidth, height: startHeight}, false
	}
	f.maximized = strings.TrimSpace(state) == "maximized"
	return f, true
}

// within is f no larger than a screen with room for width by height, which are
// 0 if that is not known, and large enough to be used.
func (f frame) within(width, height int) frame {
	f.width, f.height = max(f.width, leastWidth), max(f.height, leastHeight)
	if width > 0 && height > 0 {
		f.width, f.height = min(f.width, width), min(f.height, height)
	}
	return f
}

// framing follows the size of the window to remember it. Only the frame thread
// touches it, and [Run] once the window is gone.
type framing struct {
	// saved is what was remembered, opened what the window opened with, which
	// is less on a smaller screen
	saved, opened frame
	// normal is the last size it had without filling the screen
	normal frame
	// changes counts the changes of the size; waiting is set until one stays
	changes int
	waiting bool
}

func newFraming(remembered string) *framing {
	saved, _ := parseFrame(remembered)
	opened := saved.within(screenRoom())
	return &framing{saved: saved, opened: opened, normal: opened}
}

// resized waits until the size stays: while one drags or the system enlarges
// the window, it is not one to go back to.
func (f *framing) resized(w *gg.Window) {
	f.changes++
	f.waiting = true
	change := f.changes
	time.AfterFunc(settled, func() {
		w.QueueCommand(func(w *gg.Window) {
			if f.waiting && change == f.changes {
				f.keep(w)
			}
		})
	})
}

// keep takes the size of the window unless it fills the screen.
func (f *framing) keep(w *gg.Window) {
	f.waiting = false
	if width, height := w.WindowSize(); !w.IsMaximized() && !w.IsFullscreen() && width > 0 && height > 0 {
		f.normal = frame{width: width, height: height}
	}
}

// last is what to remember of the window that has closed. It is changed only
// if the user changed something: a window that had to be smaller on a small
// screen is as large as before on the next one.
func (f *framing) last(w *gg.Window) (now frame, changed bool) {
	if f.waiting {
		f.keep(w)
	}
	now = f.saved
	if f.normal.width != f.opened.width || f.normal.height != f.opened.height {
		now = f.normal
	}
	now.maximized = w.IsMaximized()
	return now, now != f.saved
}
