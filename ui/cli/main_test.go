// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDebugCmd(t *testing.T) {
	t.Run("shows the config file given by flag and its values", func(t *testing.T) {
		configPath := writeConfig(t, t.TempDir(), "custom_config.yaml", `
database:
  type: sqlite
  dsn: "file:custom.db?mode=memory"
language: de
`)
		out, err := run(t, newTestApp(t), "", "debug", "--config", configPath)
		if err != nil {
			t.Fatalf("debug: %v", err)
		}
		for _, want := range []string{configPath, "language: de  # " + configPath, "config = " + configPath} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%s", want, out)
			}
		}
	})

	t.Run("shows keymaster environment variables", func(t *testing.T) {
		t.Setenv("KEYMASTER_TEST_VAR", "visible")
		out, err := run(t, newTestApp(t), "", "debug")
		if err != nil || !strings.Contains(out, "KEYMASTER_TEST_VAR=visible") {
			t.Errorf("err = %v, output:\n%s", err, out)
		}
	})

	t.Run("runs on a broken config", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "keymaster.yaml", "unknown: 1\n")
		out, err := run(t, NewApp([]string{dir}), "", "debug")
		if err != nil || !strings.Contains(out, "config error:") || !strings.Contains(out, filepath.Join(dir, "keymaster.yaml")) {
			t.Errorf("err = %v, output:\n%s", err, out)
		}
	})
}
