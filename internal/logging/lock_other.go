// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !unix && !windows

package logging

import (
	"errors"
	"os"
)

// lockFile fails: this platform has no file locks to coordinate processes.
func lockFile(*os.File) error {
	return errors.New("log file locking is unsupported on this platform")
}

// unlockFile fails, see lockFile.
func unlockFile(*os.File) error {
	return errors.New("log file locking is unsupported on this platform")
}
