// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build notui

package cli

import (
	"context"
	"errors"
)

// tuiBuilt reports the TUI in this build (the notui tag drops it).
const tuiBuilt = false

func runTUIFrontend(context.Context, frontendRun) error {
	return errors.New("the TUI is not included in this build")
}

// pickProfileFrontend has no picker to ask with.
func pickProfileFrontend(context.Context, []profileChoice, uiPrefs) (string, error) {
	return "", errProfileAmbiguous()
}
