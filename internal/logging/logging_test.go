// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConsoleLevels(t *testing.T) {
	tests := []struct {
		verbosity int
		want      []string
	}{
		{0, []string{"error"}},
		{1, []string{"warning", "error"}},
		{2, []string{"info", "warning", "error"}},
		{3, []string{"debug", "info", "warning", "error"}},
	}
	for _, tt := range tests {
		t.Run(string(rune('0'+tt.verbosity)), func(t *testing.T) {
			var output bytes.Buffer
			logger, _, _, err := New(&output, tt.verbosity, "", "info", 7)
			if err != nil {
				t.Fatal(err)
			}
			logger.Debug("debug")
			logger.Info("info")
			logger.Warn("warning")
			logger.Error("error")
			for _, message := range []string{"debug", "info", "warning", "error"} {
				found := strings.Contains(output.String(), message)
				if found != contains(tt.want, message) {
					t.Errorf("message %q presence = %v; output %q", message, found, output.String())
				}
			}
		})
	}
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func TestFileAndConsoleAreIndependent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keymaster.log")
	var output bytes.Buffer
	logger, console, file, err := New(&output, 0, path, "debug", 7)
	if err != nil {
		t.Fatal(err)
	}
	logger = logger.With("component", "test")
	logger.Debug("file only", "count", 2)
	logger.Error("both")
	console.SetEnabled(false)
	logger.Error("while TUI runs")
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "file only") || strings.Contains(output.String(), "while TUI runs") || !strings.Contains(output.String(), "both") {
		t.Fatalf("unexpected console output: %q", output.String())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 3 {
		t.Fatalf("got %d file records, want 3: %s", len(lines), data)
	}
	var record map[string]any
	if err := json.Unmarshal(lines[0], &record); err != nil {
		t.Fatal(err)
	}
	if record["level"] != "DEBUG" || record["msg"] != "file only" || record["component"] != "test" || record["count"] != float64(2) {
		t.Fatalf("unexpected JSON record: %v", record)
	}
}

func TestInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct {
		path  string
		level string
	}{
		{"", "invalid"},
		{t.TempDir(), slog.LevelInfo.String()},
	} {
		_, _, _, err := New(&bytes.Buffer{}, 0, tc.path, tc.level, 7)
		if err == nil {
			t.Fatalf("New(%q, %q) succeeded", tc.path, tc.level)
		}
	}
	if _, _, _, err := New(&bytes.Buffer{}, 0, "", "info", -1); err == nil {
		t.Fatal("negative retention was accepted")
	}
}
