// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build darwin && arm64

package gui

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/metal"
)

func available() error { return nil }

// start runs the window on the Metal backend, returning its errors.
func start(w *gg.Window) error {
	b, err := metal.New(w)
	if err != nil {
		return err
	}
	defer b.Destroy()
	b.Run(w)
	return nil
}
