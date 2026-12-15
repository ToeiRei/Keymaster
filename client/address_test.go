// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import "testing"

func TestAddress(t *testing.T) {
	for _, tc := range []struct {
		host string
		port int
		want string
	}{
		{"forge.example", 22, "git@forge.example"},
		{"forge.example", 0, "git@forge.example"},
		{"forge.example", 2222, "git@forge.example:2222"},
		{"::1", 22, "git@::1"},
		{"::1", 2222, "git@[::1]:2222"},
	} {
		if got := Address("git", tc.host, tc.port); got != tc.want {
			t.Errorf("Address(git, %s, %d) = %q, want %q", tc.host, tc.port, got, tc.want)
		}
	}
}
