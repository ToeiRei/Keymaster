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
	"time"

	log "github.com/charmbracelet/log"

	"github.com/spf13/viper"
	"github.com/toeirei/keymaster/core"
	"github.com/toeirei/keymaster/core/deploy"
	"github.com/toeirei/keymaster/ui/i18n"
	"golang.org/x/crypto/ssh"
)

// setupTestDB initializes an in-memory SQLite database for isolated testing.
// It configures viper to use this database and ensures the i18n system is ready.
func setupTestDB(t *testing.T) {
	t.Helper()

	// Ensure tests are isolated from any previously loaded configuration.
	viper.Reset()
	// Disable background session reaper during tests.
	t.Setenv("KEYMASTER_DISABLE_SESSION_REAPER", "1")

	// Reset core defaults to avoid cross-test pollution from earlier tests.
	core.SetDefaultKeyReader(nil)
	core.SetDefaultKeyLister(nil)
	core.SetDefaultAccountSerialUpdater(nil)
	core.SetDefaultKeyImporter(nil)
	core.SetDefaultAuditWriter(nil)
	core.SetDefaultAccountManager(nil)
	core.SetDefaultDBInit(nil)
	core.SetDefaultDBIsInitialized(nil)

	// Use a unique in-memory SQLite database per test to avoid on-disk file
	// handles that can cause intermittent cleanup failures on some runners.
	// Construct a unique in-memory DSN using the TempDir basename so each
	// test gets an isolated DB instance.
	tmpDir := t.TempDir()
	base := fmt.Sprintf("%d_%s", time.Now().UnixNano(), filepath.Base(tmpDir))
	dsn := fmt.Sprintf("file:%s_keymaster_test?mode=memory&cache=shared", base)

	viper.Set("database.type", "sqlite")
	viper.Set("database.dsn", dsn)
	viper.Set("language", "en") // Use a consistent language for tests

	// Initialize i18n and the database
	i18n.Init("en")
	// Ensure core defaults (adapters) are wired for this test run. Some
	// earlier tests may clear global defaults; re-register deploy defaults
	// to make test behavior deterministic.
	deploy.InitializeDefaults()

	if err := core.InitDB("sqlite", dsn); err != nil {
		t.Fatalf("Failed to initialize test database: %v", err)
	}
	// Ensure core considers DB initialized during tests.
	core.SetDefaultDBIsInitialized(func() bool { return true })
	// Reset injected defaults after test to avoid cross-test pollution.
	t.Cleanup(func() {
		core.SetDefaultDBIsInitialized(nil)
		core.ResetStoreForTests()
		// Attempt to remove the on-disk DB file repeatedly. On some OSes
		// (Windows/CI runners) file handles may linger briefly; retrying
		// removal helps ensure TempDir cleanup succeeds.
		// This is a best-effort cleanup to reduce intermittent test flakes.
		for i := 0; i < 10; i++ {
			if err := os.Remove(dsn); err == nil || os.IsNotExist(err) {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	})
}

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

// newMockSSHServer creates a basic SSH server config using a key from the given file path.
func newMockSSHServer(keyPath ...string) (*ssh.ServerConfig, ssh.Signer, error) {
	// Default to the strong ed25519 key if no path is provided.
	path := "../../testdata/ssh_host_ed25519_key"
	if len(keyPath) > 0 {
		path = keyPath[0]
	}

	privateKeyBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("could not read test private key: %w", err)
	}
	privateKey, err := ssh.ParsePrivateKey(privateKeyBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("could not parse test private key: %w", err)
	}
	config := &ssh.ServerConfig{
		// No authentication needed, we just need to present the host key.
		NoClientAuth: true,
	}
	config.AddHostKey(privateKey)
	return config, privateKey, nil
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
		setupTestDB(t)
		// Set a specific env var to trigger the loop body in debug.go
		t.Setenv("KEYMASTER_TEST_VAR", "visible")
		output := executeCommand(t, nil, "debug")
		if !strings.Contains(output, "KEYMASTER_TEST_VAR=visible") {
			t.Errorf("Expected debug output to contain env var, got:\n%s", output)
		}
	})
}

