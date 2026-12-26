// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build linux || windows

package gui

import (
	"os"
	"runtime"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/gl"
)

// available needs a display on Linux; Windows always has one.
func available() error {
	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return ErrNoDisplay
	}
	return nil
}

// start runs the window on the OpenGL backend. Unlike gl.Run it returns
// backend errors instead of exiting the process.
func start(w *gg.Window) error {
	b, err := gl.New(w)
	if err != nil {
		return err
	}
	defer b.Destroy()
	b.Run(w)
	return nil
}
