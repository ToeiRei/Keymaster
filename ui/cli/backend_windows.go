// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !noserver

package cli

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// detached are the ways to start a process apart from this one, best first: a
// terminal may end all processes of its job when it closes, unless they left
// it, which not every job allows.
var detached = []func(*exec.Cmd){
	func(cmd *exec.Cmd) { cmd.SysProcAttr = withFlags(windows.CREATE_BREAKAWAY_FROM_JOB) },
	func(cmd *exec.Cmd) { cmd.SysProcAttr = withFlags(0) },
}

func withFlags(flags uint32) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP | flags}
}
