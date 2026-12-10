// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"strings"
	"testing"
)

func TestNewApp_RegistersSubcommandsAndVersion(t *testing.T) {
	// Preserve globals
	oldV := version
	oldC := gitCommit
	oldD := buildDate
	version = "v9.9.9"
	gitCommit = "deadbeef"
	buildDate = "2025-01-02T15:04:05Z"
	defer func() {
		version = oldV
		gitCommit = oldC
		buildDate = oldD
	}()

	cmd := newTestApp(t)

	// Version should include our values
	if !strings.Contains(cmd.Version, "v9.9.9") {
		t.Fatalf("expected version to contain v9.9.9, got %s", cmd.Version)
	}

	// Ensure common subcommands exist
	names := []string{"deploy", "rotate-key", "audit", "version"}
	for _, n := range names {
		if cmd.Command(n) == nil {
			t.Fatalf("expected subcommand %s to be registered", n)
		}
	}
}
