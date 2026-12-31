// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows a file in the file manager of the system.

package settings

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
)

// revealing is the command that shows the file at path in the file manager
// of the system goos, marked where that is possible; nil if there is none.
func revealing(goos, path string) []string {
	switch goos {
	case "darwin":
		return []string{"open", "-R", path}
	case "windows":
		return []string{"explorer", "/select,", path}
	case "linux", "freebsd", "openbsd", "netbsd":
		return []string{"xdg-open", filepath.Dir(path)}
	}
	return nil
}

// canReveal tells whether this computer has a way to show files.
var canReveal = func() bool {
	cmd := revealing(runtime.GOOS, "")
	if cmd == nil {
		return false
	}
	_, err := exec.LookPath(cmd[0])
	return err == nil
}()

// startReveal shows the file at path, or its folder if there is no such file
// yet; tests replace it.
var startReveal = func(path string) error {
	cmd := revealing(runtime.GOOS, path)
	if _, err := os.Stat(path); err != nil {
		dir := filepath.Dir(path)
		if _, err := os.Stat(dir); err != nil {
			return err
		}
		if runtime.GOOS != "linux" && len(cmd) > 1 {
			cmd = []string{cmd[0], dir}
		}
	}
	// the Explorer ends with an error even if all went well
	if err := exec.Command(cmd[0], cmd[1:]...).Run(); err != nil && runtime.GOOS != "windows" {
		return fmt.Errorf("%s: %w", cmd[0], err)
	}
	return nil
}

// reveal shows the file at path in the file manager.
func reveal(path string) func(*gg.Window) {
	return func(w *gg.Window) {
		kit.Go(w, func(context.Context) error { return startReveal(path) }, func(w *gg.Window, err error) {
			if err != nil {
				kit.Error(w, i18n.T("gui.settings.show_file"), err)
			}
		})
	}
}
