// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build unix

package logging

import "golang.org/x/sys/unix"

// openFlagsNoFollow keeps opens from following a symlink and from waiting
// for a FIFO reader. O_NONBLOCK has no effect on regular files.
const openFlagsNoFollow = unix.O_NOFOLLOW | unix.O_NONBLOCK
