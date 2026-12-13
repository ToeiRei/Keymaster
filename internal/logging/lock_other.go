// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !unix && !windows

package logging

import (
	"errors"
	"os"
)

func lockFile(*os.File) error {
	return errors.New("log file locking is unsupported on this platform")
}

func unlockFile(*os.File) error {
	return errors.New("log file locking is unsupported on this platform")
}
