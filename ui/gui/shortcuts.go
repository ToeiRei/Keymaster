// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file carries out the keyboard shortcuts that apply to the whole
// window.

package gui

import (
	"errors"
	"unicode"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/sound"
)

// shortcuts gets the events no control has used, so a letter typed into a field
// never comes here.
func shortcuts(e *gg.Event, w *gg.Window) {
	if e.Type == gg.EventKeyDown {
		stage.SkipOpening(w)
	}
	if e.Type == gg.EventChar && !stage.Typing(w) && !w.DialogIsVisible() {
		if part, done := stage.Unlocks(w, unicode.ToLower(rune(e.CharCode))); part {
			e.IsHandled = true
			if done {
				gg.State[app](w).unlock(w)
			}
			return
		}
	}
	// held down, the keys would start one window after the other
	if c := kit.CommandOf(e); c != kit.NoCommand && (c != kit.Restart || !e.KeyRepeat) && gg.State[app](w).command(w, c) {
		e.IsHandled = true
		w.InvalidateLayout()
	}
}

// unlock shows the pattern that was found.
func (a *app) unlock(w *gg.Window) {
	stage.Begin(w, stage.Glyphs)
	stage.UseBackdrop(w, stage.Glyphs)
	width, height := w.WindowSize()
	stage.Wave(w, (float32(width)+navSize(w))/2, float32(height)/2)
	if err := a.settings().Change(w, func(p *Prefs) { p.Unlock(stage.Glyphs) }); err != nil {
		kit.Error(w, tr("menu.settings"), errors.New(i18n.T("settings.save_failed", err)))
	}
	w.InvalidateLayout()
}

// restart starts the program again, on the database one works on. A page that
// covers the window may be at work, so it asks first; a dialog has to be
// answered before.
func (a *app) restart(w *gg.Window) bool {
	if a.opts.Restart == nil || a.restarting || w.DialogIsVisible() {
		return false
	}
	again := func(w *gg.Window) {
		// the keys may be pressed again before the window is gone
		a.restarting = true
		sound.Stop()
		a.opts.Restart(a.opts.Profile)
		w.Close()
	}
	if kit.Covered(w) != nil {
		kit.Confirm(w, tr("gui.restart_title"), tr("gui.restart_body"), again)
	} else {
		again(w)
	}
	return true
}

// command does c in the window and reports whether there was something to do.
func (a *app) command(w *gg.Window, c kit.Command) bool {
	switch {
	case stage.PopupOpen(w):
		return false
	case c == kit.Save:
		// also in a dialog and on a page that covers the window
		return stage.PressSave(w)
	case c == kit.Restart:
		return a.restart(w)
	case w.DialogIsVisible() || kit.Covered(w) != nil || stage.Typing(w) && c != kit.New:
		return false
	case c == kit.Back:
		return a.back(w)
	case c == kit.Forward:
		return a.forward(w)
	case c == kit.Sidebar:
		a.toggleNav(w)
		return true
	case c == kit.Help:
		a.show(w, "help")
		return true
	case c == kit.Quit:
		// a letter typed by mistake must not close the window: as in the
		// terminal interface it does so in the menu only
		if !w.IsFocus(navID) {
			return false
		}
		w.Close()
		return true
	}
	if p, ok := a.pages[a.page].(kit.Commander); ok && p.Command(w, c) {
		return true
	}
	if p, ok := a.pages[a.page].(kit.Refresher); ok && c == kit.Reload {
		p.Refresh(w)
		return true
	}
	return false
}
