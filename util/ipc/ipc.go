// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package ipc connects processes of one user on one machine: a named pipe on
// Windows, a Unix socket elsewhere. Other users can neither connect nor pose
// as the listener.
package ipc

import (
	"errors"
	"io"
	"net"
	"slices"
)

var (
	// ErrNotRunning reports that nobody listens.
	ErrNotRunning = errors.New("nobody listens")
	// ErrInUse reports that another process listens already.
	ErrInUse = errors.New("another process listens already")
	// ErrForeign reports a listener, or a place for one, of another user.
	ErrForeign = errors.New("belongs to another user")
)

// HungUp tells whether err means that the other side closed the connection.
func HungUp(err error) bool {
	return slices.ContainsFunc(slices.Concat(hungUp, []error{io.EOF, io.ErrUnexpectedEOF, net.ErrClosed}), func(target error) bool { return errors.Is(err, target) })
}
