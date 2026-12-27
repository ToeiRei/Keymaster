// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file starts the program again as a new process on Windows, which
// cannot replace a running one.

package cli

import (
	"os"
	"os/exec"
)

// relaunch starts the program, as it is on disk now, beside this process,
// which ends: Windows cannot replace one.
func relaunch(args, env []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	for _, detach := range detached {
		cmd := exec.Command(exe, args...)
		cmd.Env = env
		detach(cmd)
		// a hidden window is for the backend, not for this one
		cmd.SysProcAttr.HideWindow = false
		if err = cmd.Start(); err == nil {
			return nil
		}
	}
	return err
}
