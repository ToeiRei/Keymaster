// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
)

// TestVerifyHeaderCommand runs the Verify line written into the file, so the
// advertised manual tamper check is known to work.
func TestVerifyHeaderCommand(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh available")
	}
	content := (&Connector{}).makeAuthorizedKeys("", 0, hardening{}, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDDCbQErAGEAaIcP/qusaYA0lf1iKN8BDqoaiRWdWVy0", []connector.DeployRecord{
		{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAIHNZuTjW6AbvvMeio0XRGrHNAKEnf5x5iIIYZJ5wni1J", Comment: "a"},
		{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAIJI8TO82AhJlhSiPbvNt5NqWK94ukqZ44aUmH+ejagRI", Comment: "g", IsGlobal: true},
	})
	var verify string
	for line := range strings.SplitSeq(content, "\n") {
		if rest, ok := strings.CutPrefix(line, "# Verify: "); ok {
			verify = rest
		}
	}

	run := func(body string) string {
		home := t.TempDir()
		if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".ssh", "authorized_keys"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(sh, "-c", verify)
		cmd.Env = append(os.Environ(), "HOME="+home)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("verify command failed: %v", err)
		}
		return strings.TrimSpace(string(out))
	}

	if got := run(content); got != "matches" {
		t.Fatalf("untouched file: got %q", got)
	}
	if got := run(strings.Replace(content, "# User Keys", "# User Keys\nssh-ed25519 AAAAevil", 1)); got != "MODIFIED" {
		t.Fatalf("tampered file: got %q", got)
	}
}
