// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package links

import (
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

func TestChanges(t *testing.T) {
	soon := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	later := soon.Add(time.Hour)
	chip := func(id int, expires time.Time) Chip[int] { return Chip[int]{id, "", expires} }
	old := []Chip[int]{chip(5, time.Time{}), chip(1, soon), chip(3, soon), chip(2, time.Time{}), chip(4, soon)}
	want := []Chip[int]{chip(6, later), chip(3, later), chip(1, soon.In(time.FixedZone("x", 3600))), chip(7, time.Time{}), chip(4, time.Time{})}

	got := Changes(old, want)

	wantChanges := []Change[int]{
		{client.LinkCreate, 6, later},
		{client.LinkUpdate, 3, later},
		{client.LinkCreate, 7, time.Time{}},
		{client.LinkUpdate, 4, time.Time{}},
		{client.LinkDelete, 5, time.Time{}},
		{client.LinkDelete, 2, time.Time{}},
	}
	if !slices.Equal(got, wantChanges) {
		t.Fatalf("changes %v, want %v", got, wantChanges)
	}
	if got := Changes(old, old); len(got) != 0 {
		t.Fatalf("unchanged links give %v", got)
	}
}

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
