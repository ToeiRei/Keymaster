// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

		func TestBootstrapReplay(t *testing.T) {
			var console, file bytes.Buffer
			logger, buffer := NewBootstrap(&console, 0)
			logger.Debug("filtered")
			logger.With("component", "startup").WithGroup("config").Info("buffered", "count", 2)
			logger.Error("visible")
			before := console.String()
			if err := buffer.Replay(&file, "info"); err != nil {
				t.Fatal(err)
			}
			if console.String() != before || strings.Count(console.String(), "visible") != 1 {
				t.Fatalf("replay changed console output: %q", console.String())
			}
			lines := bytes.Split(bytes.TrimSpace(file.Bytes()), []byte("\n"))
			if len(lines) != 2 {
				t.Fatalf("file records = %d, want 2: %s", len(lines), file.String())
			}
			var record struct {
				Message   string `json:"msg"`
				Component string `json:"component"`
				Time      string `json:"time"`
				Config    struct {
					Count int `json:"count"`
				} `json:"config"`
			}
			if err := json.Unmarshal(lines[0], &record); err != nil {
				t.Fatal(err)
			}
			if record.Message != "buffered" || record.Component != "startup" || record.Config.Count != 2 || record.Time == "" {
				t.Fatalf("unexpected replayed record: %+v", record)
			}
			logger.Info("late bootstrap record")
			if !strings.Contains(file.String(), "late bootstrap record") {
				t.Fatalf("record from an existing bootstrap logger was lost: %s", file.String())
			}
		}

		func TestBootstrapConcurrentRecords(t *testing.T) {
			var console, file bytes.Buffer
			logger, buffer := NewBootstrap(&console, 0)
			var wg sync.WaitGroup
			for range 50 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					logger.Info("concurrent")
				}()
			}
			if err := buffer.Replay(&file, "info"); err != nil {
				t.Fatal(err)
			}
			wg.Wait()
			if got := strings.Count(file.String(), `"msg":"concurrent"`); got != 50 {
				t.Fatalf("got %d records, want 50", got)
			}
		}

		type failingWriter struct{}

		func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

		func TestBootstrapFailures(t *testing.T) {
			var console bytes.Buffer
			logger, buffer := NewBootstrap(&console, 0)
			logger.Info("before failure")
			if err := buffer.Replay(failingWriter{}, "info"); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("replay error = %v", err)
			}
			logger.Info(strings.Repeat("x", maxBootstrapBytes))
			if !strings.Contains(console.String(), "startup log buffer full") {
				t.Fatal("buffer overflow was not reported")
			}
		}

		func TestErrorCategory(t *testing.T) {
			for _, tt := range []struct {
				err  error
				want string
			}{
				{fmt.Errorf("secret: %w", os.ErrPermission), "permission_denied"},
				{fmt.Errorf("secret: %w", os.ErrNotExist), "not_found"},
				{context.DeadlineExceeded, "timeout"},
				{context.Canceled, "canceled"},
				{errors.New("secret"), "other"},
			} {
				if got := ErrorCategory(tt.err); got != tt.want {
					t.Errorf("category = %q, want %q", got, tt.want)
				}
			}
		}
	}
	if _, _, _, err := New(&bytes.Buffer{}, 0, "", "info", -1); err == nil {
		t.Fatal("negative retention was accepted")
	}
}
