// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !windows

// This file starts the program again by replacing the running process, on
// systems other than Windows.
package cli

import (
	"os"
	"syscall"
)

// relaunch puts the program, as it is on disk now, in the place of this
// process, so a terminal or a launcher waiting for it goes on waiting.
func relaunch(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, append([]string{os.Args[0]}, args...), os.Environ())
}
