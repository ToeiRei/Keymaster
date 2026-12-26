// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"testing"
	"time"
)

func TestKeyExpiry(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		at   time.Time
		want Expiry
	}{
		{time.Time{}, ExpiryNever},
		{now, ExpiryPast},
		{now.Add(time.Hour), ExpirySoon},
		{now.Add(ExpiresSoon), ExpirySoon},
		{now.Add(ExpiresSoon + time.Hour), ExpiryLater},
	} {
		if got := KeyExpiry(PublicKey{ExpiresAt: tc.at}, now); got != tc.want {
			t.Errorf("KeyExpiry(%v) = %v, want %v", tc.at, got, tc.want)
		}
	}
}
