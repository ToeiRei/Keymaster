// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package main

import "testing"

func TestProfilesFileResolves(t *testing.T) {
	profiles, err := load("../../build/profiles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"full": "", "tui": "nogui", "cli": "notui,nogui", "server": "notui,nogui", "client": "noserver,noadmin"}
	for name, w := range want {
		if got, err := tags(profiles, name); err != nil || got != w {
			t.Errorf("tags(%s) = %q, %v; want %q", name, got, err, w)
		}
	}
	for name := range profiles {
		if _, err := tags(profiles, name); err != nil {
			t.Errorf("profile %s: %v", name, err)
		}
	}
}

func TestBadProfilesAreRejected(t *testing.T) {
	profiles := map[string][]string{"none": {}, "bare": {"server", "admin"}, "typo": {"cli", "web"}}
	for _, name := range []string{"none", "bare", "typo", "missing"} {
		if got, err := tags(profiles, name); err == nil {
			t.Errorf("tags(%s) = %q, want an error", name, got)
		}
	}
}
