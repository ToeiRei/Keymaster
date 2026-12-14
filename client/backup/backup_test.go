// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package backup

import (
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

func TestFileName(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for name, want := range map[string]string{
		"":           "keymaster-backup-2026-01-02.json.zst",
		"b.json":     "b.json.zst",
		"b.json.zst": "b.json.zst",
	} {
		if got := FileName(name, now); got != want {
			t.Errorf("FileName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestAudit(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		on        bool
		days, max int
		want      client.ExportOptions
	}{
		{false, 7, 100, client.ExportOptions{}},
		{true, 0, 0, client.ExportOptions{true, time.Time{}, 0}},
		{true, 7, 100, client.ExportOptions{true, time.Date(2026, 3, 3, 12, 0, 0, 0, time.UTC), 100}},
	} {
		if got := Audit(tc.on, tc.days, tc.max, now); got != tc.want {
			t.Errorf("Audit(%v, %d, %d) = %+v, want %+v", tc.on, tc.days, tc.max, got, tc.want)
		}
	}
}
