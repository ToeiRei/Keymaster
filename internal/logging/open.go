// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// openRegular opens path with flag (plus O_CREATE semantics if given) only if
// it is, or becomes, a regular file. Symlinks, FIFOs, devices and directories
// are refused, so a log path can neither redirect writes elsewhere nor block
// the program: on Unix the open itself does not follow symlinks and does not
// wait for a FIFO reader, and everywhere the opened file must be the regular
// file that was checked before.
func openRegular(path string, flag int) (*os.File, error) {
	before, err := os.Lstat(path)
	switch {
	case err == nil && !before.Mode().IsRegular():
		return nil, notRegular(path, before.Mode())
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, err
	case err != nil:
		before = nil
	}
	f, err := os.OpenFile(path, flag|openFlagsNoFollow, 0600)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	switch {
	case err != nil:
		return nil, errors.Join(err, f.Close())
	case !after.Mode().IsRegular():
		return nil, errors.Join(notRegular(path, after.Mode()), f.Close())
	case before != nil && !os.SameFile(before, after):
		return nil, errors.Join(fmt.Errorf("log path changed while opening: %s", path), f.Close())
	}
	return f, nil
}

// notRegular is the error for a log path that is not a regular file.
func notRegular(path string, mode fs.FileMode) error {
	return fmt.Errorf("log path is not a regular file (%s): %s", mode.Type(), path)
}
