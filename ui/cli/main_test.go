// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//nolint:errcheck
package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	log "github.com/charmbracelet/log"

	"github.com/spf13/viper"
)

// executeCommand runs a cobra command with the given arguments and captures its output.
// It can optionally take an `io.Reader` to mock stdin for interactive commands.
func executeCommand(t *testing.T, stdin io.Reader, args ...string) string {
	t.Helper()

	// Redirect stdout and stderr to a buffer so we capture log output.
	oldOut := os.Stdout
	oldErr := os.Stderr
	r, w, _ := os.Pipe()
	os.Stdout = w
	os.Stderr = w
	// Try to redirect the charmbracelet logger to the pipe so package-level logs
	// are captured by the test. If the logger supports SetOutput, this will
	// direct its output to our pipe.
	log.SetOutput(w)
	defer log.SetOutput(os.Stderr)
	defer func() {
		os.Stdout = oldOut
		os.Stderr = oldErr
	}()

	// Redirect stdin if a reader is provided
	if stdin != nil {
		oldIn := os.Stdin
		os.Stdin = stdin.(*os.File)
		defer func() {
			os.Stdin = oldIn
		}()
	}

	// Create a new root command for each test to ensure isolation
	root := NewRootCmd()
	// Prevent accidental interactive TUI launches in tests.
	// Executing the root command with no args launches the TUI; fail fast
	// so CI/test runners don't hang.
	if len(args) == 0 {
		t.Fatalf("attempted to execute root command with no args; tests must provide args to avoid launching the interactive TUI")
	}
	root.SetArgs(args)

	// Execute the command
	if err := root.Execute(); err != nil {
		t.Fatalf("command execution failed: %v", err)
	}

	// Read the output from the buffer
	w.Close()
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatalf("failed to read command output: %v", err)
	}

	return buf.String()
}

func TestConfigHandling(t *testing.T) {
	// Helper to set up a temporary directory for config tests
	setup := func(t *testing.T) (string, func()) {
		t.Helper()
		viper.Reset() // Reset viper before each test
		cfgFile = ""  // Reset global config file flag

		// Create a temporary directory for the test
		tmpDir, err := os.MkdirTemp("", "keymaster-config-test-*")
		if err != nil {
			t.Fatalf("Failed to create temp dir: %v", err)
		}

		// Return a cleanup function
		return tmpDir, func() {
			os.RemoveAll(tmpDir)
			viper.Reset()
			cfgFile = ""
		}
	}

	t.Run("should read values from a valid config file specified by flag", func(t *testing.T) {
		tmpDir, cleanup := setup(t)
		defer cleanup()

		// Create a custom config file
		customConfig := `
database:
  type: sqlite
  dsn: "file:custom.db?mode=memory"
language: de
`
		configPath := filepath.Join(tmpDir, "custom_config.yaml")
		if err := os.WriteFile(configPath, []byte(customConfig), 0644); err != nil {
			t.Fatalf("Failed to write custom config file: %v", err)
		}

		// Execute the debug command with the --config flag
		// We use "debug" because it prints the used config file and settings
		output := executeCommand(t, nil, "debug", "--config", configPath)

		// Verify that the output confirms the config file was used
		expectedOutput := fmt.Sprintf("Config file used: %s", configPath)
		if !strings.Contains(output, expectedOutput) {
			t.Errorf("Expected output to contain '%s', but it didn't.\nOutput:\n%s", expectedOutput, output)
		}

		// Verify that the settings were actually loaded (debug command dumps viper settings as JSON)
		if !strings.Contains(output, `"language": "de"`) {
			t.Errorf("Expected output to contain '\"language\": \"de\"', but it didn't.\nOutput:\n%s", output)
		}
	})

	t.Run("should display keymaster environment variables in debug output", func(t *testing.T) {
		tmpDir, cleanup := setup(t)
		defer cleanup()
		t.Setenv("XDG_CONFIG_HOME", tmpDir)
		// Set a specific env var to trigger the loop body in debug.go
		t.Setenv("KEYMASTER_TEST_VAR", "visible")
		output := executeCommand(t, nil, "debug")
		if !strings.Contains(output, "KEYMASTER_TEST_VAR=visible") {
			t.Errorf("Expected debug output to contain env var, got:\n%s", output)
		}
	})
}
