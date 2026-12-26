// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package gui

import "testing"

// What tells about the past and the tool itself is in the last group, what
// changes hosts in the one before.
func TestNavigationGroups(t *testing.T) {
	want := map[string]string{"deploy": "menu.group_work", "verify": "menu.group_work", "analytics": "menu.group_system", "auditlog": "menu.group_system", "database": "menu.group_system"}
	last, seen := "-", map[string]bool{}
	for _, p := range pages {
		if g, ok := want[p.id]; ok && g != p.group {
			t.Errorf("%s in %s", p.id, p.group)
		}
		if p.group != last && seen[p.group] {
			t.Errorf("%s is apart from its group", p.id)
		}
		last, seen[p.group] = p.group, true
	}
}
