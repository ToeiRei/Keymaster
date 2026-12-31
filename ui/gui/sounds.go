// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file starts the window with its opening and turns the opening sound on
// or off by logo clicks.

package gui

import (
	"errors"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"

	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/sound"
)

// loudClicks on the logo, one soon after the other, let the opening of the
// window sound from then on; as many again end that.
const loudClicks = 10

// open starts the window with its opening, which sounds if that was found.
func (a *app) open(w *gg.Window) {
	if !a.settings().Prefs().Sound {
		stage.BeginOpening(w, nil)
		return
	}
	stage.BeginOpening(w, func() func() (time.Duration, bool) { return a.play(sound.Opening()) })
}

// uncover shows the buttons of the window as the opening gives way.
func (a *app) uncover(w *gg.Window) {
	if covered := 1 - stage.Opened(w); covered != a.covered {
		if a.covered == 1 && covered == 0 && !stage.Reduced(w) && a.sounds != nil {
			// it was skipped, and its sound with it
			sound.Stop()
		}
		a.covered = covered
		showButtons(1 - covered)
		// the system lays them out anew for this
		lightsEnd(w)
	}
}

// lightsEnd puts the system's buttons of the window in their place and tells
// where they end, 0 without them.
func lightsEnd(w *gg.Window) float32 {
	if w.IsFullscreen() || !w.TitlebarArea().NativeControls {
		return 0
	}
	return placeButtons(stage.TitleHeight(w))
}

// play plays a sound; a window in a test is silent.
func (a *app) play(file []byte) func() (time.Duration, bool) {
	if a.sounds == nil {
		return nil
	}
	return a.sounds(file)
}

// logoClicked turns the sound on, which the opening shows at once, or off.
func (a *app) logoClicked(w *gg.Window, times int) {
	if times%loudClicks != 0 {
		return
	}
	if err := a.settings().Change(w, func(p *Prefs) { p.Sound = !p.Sound }); err != nil {
		kit.Error(w, tr("menu.settings"), errors.New(i18n.T("settings.save_failed", err)))
		return
	}
	if a.settings().Prefs().Sound {
		a.open(w)
	} else {
		a.play(sound.Off())
	}
}
