// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build nogui

package cli

import (
	"context"
	"errors"
)

// guiBuilt reports the GUI in this build (the nogui tag drops it).
const guiBuilt = false

var errNoGUI = errors.New("the graphical interface is not included in this build")

func guiAvailable() error { return errNoGUI }

func runGUIFrontend(context.Context, frontendRun) error { return errNoGUI }

func pickProfileGUI(context.Context, []profileChoice, uiPrefs) (string, error) {
	return "", errNoGUI
}
