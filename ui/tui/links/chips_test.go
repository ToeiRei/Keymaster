// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package links

import (
	"testing"
	"time"
)

func TestChipActive(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		expires time.Time
		active  bool
	}{
		{time.Time{}, true},
		{now.Add(time.Minute), true},
		{now, true},
		{now.Add(-time.Minute), false},
	} {
		if got := (Chip[int]{1, "", tc.expires}).Active(now); got != tc.active || got == Expired(tc.expires, now) {
			t.Errorf("expires %v: active %v, want %v", tc.expires, got, tc.active)
		}
	}
}
