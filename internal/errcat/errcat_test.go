// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package errcat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestOf(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("secret: %w", os.ErrPermission), "permission_denied"},
		{fmt.Errorf("secret: %w", os.ErrNotExist), "not_found"},
		{fmt.Errorf("secret: %w", os.ErrExist), "already_exists"},
		{context.DeadlineExceeded, "timeout"},
		{context.Canceled, "canceled"},
		{errors.New("secret"), "other"},
	} {
		if got := Of(tt.err); got != tt.want {
			t.Errorf("Of(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}
