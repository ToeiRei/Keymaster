// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package gui

import (
	"errors"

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
	stage.BeginOpening(w)
	if a.settings().Prefs().Sound {
		a.play(sound.Opening())
	}
}

// play plays a sound; a window in a test is silent.
func (a *app) play(file []byte) {
	if a.sounds != nil {
		a.sounds(file)
	}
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
