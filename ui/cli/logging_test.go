// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestExecuteConfiguresLogging(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")
	configPath := filepath.Join(dir, "keymaster.yaml")
	config := fmt.Sprintf("logging:\n  path: %q\n  level: debug\n  retention_days: 0\n", path)
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("KEYMASTER_TEST_SECRET", "must-not-appear-in-logs")
	viper.Reset()
	t.Cleanup(viper.Reset)
	oldArgs, oldStderr := os.Args, os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Args, os.Stderr = oldArgs, oldStderr
		reader.Close()
	})
	os.Args = []string{"keymaster", "-vvv", "--config", configPath, "version"}
	os.Stderr = writer
	err = Execute()
	os.Stderr = oldStderr
	if closeErr := writer.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	output, readErr := io.ReadAll(reader)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if appConfig.Logging.RetentionDays != 0 {
		t.Fatalf("retention = %d, want 0", appConfig.Logging.RetentionDays)
	}
	if !strings.Contains(string(output), "logging initialized") {
		t.Fatalf("verbose console output missing debug message: %s", output)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "must-not-appear-in-logs") || strings.Contains(string(output), "must-not-appear-in-logs") {
		t.Fatal("secret was logged")
	}
	found := false
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("invalid JSON log record: %v", err)
		}
		if record["msg"] == "command started" && record["command"] == "keymaster version" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing command event: %s", data)
	}
}
