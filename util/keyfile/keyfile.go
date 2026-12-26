// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package keyfile writes private keys to files.
package keyfile

import (
	"errors"
	"fmt"
	"os"
)

// Write writes a new file readable by the owner only; it never overwrites
// one and removes what it could not write completely.
func Write(path string, privateKey []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(privateKey)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr == nil && closeErr == nil {
		return nil
	}
	if err := os.Remove(path); err != nil {
		return errors.Join(writeErr, closeErr, fmt.Errorf("could not remove incomplete key file: %w", err))
	}
	return errors.Join(writeErr, closeErr)
}
