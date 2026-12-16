// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/buildvars"
)

// setBuild sets the build description for the duration of the test.
func setBuild(t *testing.T, full, commit, date string) {
	t.Helper()
	oldF, oldC, oldD := buildvars.Full, buildvars.Commit, buildvars.Date
	t.Cleanup(func() { buildvars.Full, buildvars.Commit, buildvars.Date = oldF, oldC, oldD })
	buildvars.Full, buildvars.Commit, buildvars.Date = full, commit, date
}

func TestNewRootCmd_RegistersSubcommandsAndVersion(t *testing.T) {
	setBuild(t, "v9.9.9", "deadbee", "2025-01-02T15:04:05Z")

	cmd := NewRootCmd()
	if cmd == nil {
		t.Fatalf("NewRootCmd returned nil")
		return
	}

	// Version should include our values
	if !strings.Contains(cmd.Version, "v9.9.9") {
		t.Fatalf("expected version to contain v9.9.9, got %s", cmd.Version)
	}

	// Ensure common subcommands exist
	names := []string{"deploy", "rotate-key", "audit", "version"}
	for _, n := range names {
		found := false
		for _, c := range cmd.Commands() {
			if c.Name() == n {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected subcommand %s to be registered", n)
		}
	}
}
