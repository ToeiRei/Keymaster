// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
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

func TestFindings(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-time.Hour)
	old := now.Add(-StaleAfter - time.Hour)
	weak := []Finding{{connector.FindingWeakKeyLine, "plain"}}
	tests := []struct {
		name     string
		health   AccountHealth
		active   bool
		rotation bool
		found    []Finding
		want     []Finding
	}{
		{"inactive accounts have none", AccountHealth{Failures: 9}, false, true, weak, nil},
		{"reached recently", AccountHealth{LastContact: recent}, true, false, nil, nil},
		{"never reached", AccountHealth{}, true, false, nil, []Finding{{FindingNeverReached, ""}}},
		{"two failures are not yet failing", AccountHealth{LastContact: recent, Failures: 2}, true, false, nil, nil},
		{"failing, stale, sorted before the connector's", AccountHealth{LastContact: old, Failures: FailingAfter, FailureCategory: "timeout"}, true, false, weak,
			[]Finding{{FindingFailing, "timeout"}, {FindingStale, old.Format(time.DateOnly)}, {connector.FindingWeakKeyLine, "plain"}}},
		{"failing without a contact is not also never reached", AccountHealth{Failures: 5, FailureCategory: "network"}, true, false, nil, []Finding{{FindingFailing, "network"}}},
		{"rotation pending", AccountHealth{LastContact: recent}, true, true, nil, []Finding{{FindingRotationPending, ""}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Findings(tt.health, tt.active, tt.rotation, tt.found, now)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Findings() = %v, want %v", got, tt.want)
			}
		})
	}
}
