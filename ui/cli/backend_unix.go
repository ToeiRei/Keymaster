// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !windows && !noserver

package cli

import (
	"os/exec"
	"syscall"
)

// detached are the ways to start a process apart from this one, best first.
var detached = []func(*exec.Cmd){
	func(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} },
}
