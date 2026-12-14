// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package errcat classifies errors into coarse categories that are safe to
// log: a category never carries an error's message or arguments. It depends
// on the standard library only, so any layer may use it.
package errcat

import (
	"context"
	"errors"
	"net"
	"os"
)

// Of classifies err without exposing its message or arguments.
func Of(err error) string {
	var networkError net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, os.ErrPermission):
		return "permission_denied"
	case errors.Is(err, os.ErrNotExist):
		return "not_found"
	case errors.Is(err, os.ErrExist):
		return "already_exists"
	case errors.As(err, &networkError) && networkError.Timeout():
		return "timeout"
	case errors.As(err, &networkError):
		return "network"
	default:
		return "other"
	}
}
