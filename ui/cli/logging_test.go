// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	stdlog "log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/internal/logging"
)

func TestStartupFileLevelAndRedaction(t *testing.T) {
	for _, level := range []string{"info", "warn"} {
		t.Run(level, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "events.log")
			configPath := filepath.Join(dir, "secret-config-name.yaml")
			content := fmt.Sprintf("logging:\n  path: %q\n  level: %s\n", path, level)
			if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CONFIG_HOME", dir)
			viper.Reset()
			t.Cleanup(viper.Reset)
			oldArgs, oldStderr := os.Args, os.Stderr
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				os.Args, os.Stderr = oldArgs, oldStderr
				_ = reader.Close()
			})
			os.Args = []string{"keymaster", "--config", configPath, "version"}
			os.Stderr = writer
			err = Execute()
			os.Stderr = oldStderr
			if closeErr := writer.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			console, readErr := io.ReadAll(reader)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(profileLogPath(path, config.LegacyProfile))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(data), `"msg":"using config"`); got != (level == "info") {
				t.Fatalf("startup info present = %v, file: %s", got, data)
			}
			if strings.Contains(string(data), "secret-config-name") || strings.Contains(string(console), "using config") {
				t.Fatalf("startup redaction or console level failed: file=%s console=%s", data, console)
			}
		})
	}
}

func TestStartupConfigFailureRemainsOnStderr(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(configPath, []byte("logging: [invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	viper.Reset()
	t.Cleanup(viper.Reset)
	oldArgs, oldStderr := os.Args, os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Args, os.Stderr = oldArgs, oldStderr
		_ = reader.Close()
	})
	os.Args = []string{"keymaster", "--config", configPath, "version"}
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
	// one error line, naming the file and the problem
	if err == nil || !strings.Contains(string(output), configPath) || !strings.Contains(string(output), "yaml: line 1") ||
		strings.Count(string(output), "\n") != 1 {
		t.Fatalf("error = %v, stderr = %q", err, output)
	}
}

func TestTUIFailureRestoresConsole(t *testing.T) {
	var output strings.Builder
	logger, console, _, err := logging.New(&output, 0, "", "info", 7)
	if err != nil {
		t.Fatal(err)
	}

	want := errors.New("TUI failed")
	err = runTUI(context.Background(), &loggingSession{console: console}, func() error {
		logger.Error("hidden")
		return want
	})
	logger.Error("visible")
	if !errors.Is(err, want) || strings.Contains(output.String(), "hidden") || !strings.Contains(output.String(), "visible") {
		t.Fatalf("error = %v, console = %q", err, output.String())
	}
}

func TestTUIClientInitializationReturnsError(t *testing.T) {
	oldConfig := appConfig
	t.Cleanup(func() { appConfig = oldConfig })
	appConfig.Database.Type = "invalid"
	cmd := NewRootCmd()
	if err := cmd.RunE(cmd, nil); err == nil || !strings.Contains(err.Error(), "initialize frontend client") {
		t.Fatalf("TUI initialization error = %v", err)
	}
}

// setupConfig writes content (unless empty) as the user config in a fresh
// XDG_CONFIG_HOME, runs setupServices and returns the config path.
func setupConfig(t *testing.T, content string) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	viper.Reset()
	t.Cleanup(viper.Reset)
	path, err := config.GetConfigPath(false)
	if err != nil {
		t.Fatal(err)
	}
	if content != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := setupServices(NewRootCmd()); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFirstRunLeavesTheLogPathOut(t *testing.T) {
	path := setupConfig(t, "")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "path:") || !strings.Contains(string(data), "level: info") {
		t.Fatalf("written config:\n%s", data)
	}
	if got, want := logPath(appConfig.Logging), filepath.Join(filepath.Dir(path), "keymaster.log"); got != want {
		t.Fatalf("log path = %q, want the default %q", got, want)
	}
}

func TestStartupDoesNotRewriteTheConfig(t *testing.T) {
	// hand-written: odd indentation, a comment, no level or retention
	content := "language:   en\n# keep the file off\nlogging:\n    path: ''\n"
	path := setupConfig(t, content)
	if data, err := os.ReadFile(path); err != nil || string(data) != content {
		t.Fatalf("config changed: %q, err = %v", data, err)
	}
	if got := logPath(appConfig.Logging); got != "" {
		t.Fatalf("log path = %q, want none", got)
	}
}

func TestSaveKeepsADisabledLogFile(t *testing.T) {
	path := setupConfig(t, "language: en\nlogging:\n  path: ''\n")
	if err := config.Save(); err != nil {
		t.Fatal(err)
	}
	viper.Reset()
	if err := setupServices(NewRootCmd()); err != nil {
		t.Fatal(err)
	}
	if got := logPath(appConfig.Logging); got != "" {
		data, _ := os.ReadFile(path)
		t.Fatalf("log path after save = %q, config:\n%s", got, data)
	}
}

func TestLogPathFromTheEnvironment(t *testing.T) {
	want := filepath.Join(t.TempDir(), "env.log")
	t.Setenv("KEYMASTER_LOGGING_PATH", want)
	setupConfig(t, "language: en\n")
	if got := logPath(appConfig.Logging); got != want {
		t.Fatalf("log path = %q, want %q", got, want)
	}
}

// executeWithStderr runs the CLI with args and returns what it wrote to stderr.
func executeWithStderr(t *testing.T, args ...string) (string, error) {
	t.Helper()
	oldArgs, oldStderr := os.Args, os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Args, os.Stderr = oldArgs, oldStderr
		_ = reader.Close()
	})
	os.Args = append([]string{"keymaster"}, args...)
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
	return string(output), err
}

func TestInvalidLoggingSettingsFallBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.log")
	configPath := filepath.Join(dir, "keymaster.yaml")
	content := fmt.Sprintf("logging:\n  path: %q\n  level: loud\n  retention_days: -3\n", path)
	if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	viper.Reset()
	t.Cleanup(viper.Reset)

	stderr, err := executeWithStderr(t, "--config", configPath, "version")
	if err != nil {
		t.Fatalf("command failed on invalid logging settings: %v", err)
	}
	for _, want := range []string{"invalid logging.level", "invalid logging.retention_days"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr misses %q: %s", want, stderr)
		}
	}
	data, err := os.ReadFile(profileLogPath(path, config.LegacyProfile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"msg":"command started"`) {
		t.Fatalf("file logging did not start at the default level: %s", data)
	}
}

func TestUnopenableLogFileKeepsCommandRunning(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "keymaster.yaml")
	// A directory cannot be opened as the log file.
	path := filepath.Join(dir, "logs")
	if err := os.Mkdir(profileLogPath(path, config.LegacyProfile), 0o700); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("logging:\n  path: %q\n", path)
	if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	viper.Reset()
	t.Cleanup(viper.Reset)

	stderr, err := executeWithStderr(t, "--config", configPath, "version")
	if err != nil {
		t.Fatalf("command failed on an unopenable log file: %v", err)
	}
	if !strings.Contains(stderr, "cannot open the log file") {
		t.Fatalf("stderr misses the fallback notice: %s", stderr)
	}
}

func TestUsageOnlyForUsageMistakes(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "keymaster.yaml")
	content := "database:\n  type: bogus\nlogging:\n  path: ''\n"
	if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)

	for _, tt := range []struct {
		name      string
		args      []string
		wantUsage bool
	}{
		{"failing command", []string{"--config", configPath, "key", "list"}, false},
		{"unknown flag", []string{"--config", configPath, "key", "list", "--no-such-flag"}, true},
		{"missing required flag", []string{"--config", configPath, "key", "add"}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			// before logging starts, slog writes through the standard logger
			var std bytes.Buffer
			oldOutput := stdlog.Writer()
			stdlog.SetOutput(&std)
			t.Cleanup(func() { stdlog.SetOutput(oldOutput) })
			stderr, err := executeWithStderr(t, tt.args...)
			if err == nil {
				t.Fatal("expected the command to fail")
			}
			if got := strings.Contains(stderr, "Usage:"); got != tt.wantUsage {
				t.Fatalf("usage shown = %v, want %v:\n%s", got, tt.wantUsage, stderr)
			}
			if strings.Contains(stderr+std.String(), "command failed") {
				t.Fatalf("terminal shows the log record:\n%s%s", stderr, std.String())
			}
		})
	}
}

func TestExecuteRestoresTheStandardLogger(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "keymaster.yaml")
	if err := os.WriteFile(configPath, []byte("logging:\n  path: ''\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	viper.Reset()
	t.Cleanup(viper.Reset)

	var output bytes.Buffer
	oldOutput, oldFlags := stdlog.Writer(), stdlog.Flags()
	stdlog.SetOutput(&output)
	stdlog.SetFlags(stdlog.Lmsgprefix)
	t.Cleanup(func() {
		stdlog.SetOutput(oldOutput)
		stdlog.SetFlags(oldFlags)
	})

	if _, err := executeWithStderr(t, "--config", configPath, "version"); err != nil {
		t.Fatal(err)
	}
	if stdlog.Flags() != stdlog.Lmsgprefix {
		t.Errorf("standard logger flags = %d, want %d", stdlog.Flags(), stdlog.Lmsgprefix)
	}
	stdlog.Print("after execute")
	if !strings.Contains(output.String(), "after execute") {
		t.Fatalf("the standard logger no longer writes to its own output: %q", output.String())
	}
}

func TestDefaultLogPath(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	nextToConfig := filepath.Join(configHome, "keymaster", "keymaster.log")
	local := filepath.Join("C:", "Users", "u", "AppData", "Local")
	env := func(vars map[string]string) func(string) string {
		return func(key string) string { return vars[key] }
	}

	for _, tt := range []struct {
		name string
		goos string
		vars map[string]string
		want string
	}{
		{"windows uses LocalAppData", "windows", map[string]string{"LOCALAPPDATA": local}, filepath.Join(local, "keymaster", "keymaster.log")},
		{"XDG_CONFIG_HOME wins on windows", "windows", map[string]string{"LOCALAPPDATA": local, "XDG_CONFIG_HOME": configHome}, nextToConfig},
		{"windows without LocalAppData", "windows", map[string]string{}, nextToConfig},
		{"linux stays next to the config", "linux", map[string]string{"LOCALAPPDATA": local}, nextToConfig},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := defaultLogPathFor(tt.goos, env(tt.vars)); got != tt.want {
				t.Errorf("defaultLogPathFor = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStartupLeavesInactiveConfigFilesUnchanged(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	viper.Reset()
	t.Cleanup(viper.Reset)
	userPath, err := config.GetConfigPath(false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(userPath), 0755); err != nil {
		t.Fatal(err)
	}
	userContent := []byte("language: en\n")
	otherContent := []byte("language: de\n")
	otherPath := filepath.Join(dir, "other.yaml")
	for path, content := range map[string][]byte{userPath: userContent, otherPath: otherContent} {
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := NewRootCmd()
	if err := cmd.ParseFlags([]string{"--config", otherPath}); err != nil {
		t.Fatal(err)
	}
	if err := setupServices(cmd); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]byte{userPath: userContent, otherPath: otherContent} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != string(want) {
			t.Fatalf("config changed: %q, err = %v", data, err)
		}
	}
}

func TestExecuteLogsTUIInitializationFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.log")
	configPath := filepath.Join(dir, "keymaster.yaml")
	badType := "no-such-database-type"
	content := fmt.Sprintf("database:\n  type: %s\nlogging:\n  path: %q\n  level: info\n", badType, path)
	if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	viper.Reset()
	t.Cleanup(viper.Reset)
	oldArgs, oldStderr := os.Args, os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Args, os.Stderr = oldArgs, oldStderr
		_ = reader.Close()
	})
	os.Args = []string{"keymaster", "--config", configPath}
	os.Stderr = writer
	err = Execute()
	os.Stderr = oldStderr
	if closeErr := writer.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err == nil || !strings.Contains(err.Error(), "initialize frontend client") {
		t.Fatalf("TUI initialization error = %v", err)
	}
	stderr, readErr := io.ReadAll(reader)
	if readErr != nil {
		t.Fatal(readErr)
	}
	// cobra prints the error itself; the log record goes to the file only
	if strings.Contains(string(stderr), "command failed") {
		t.Errorf("terminal shows the log record: %s", stderr)
	}
	data, readErr := os.ReadFile(profileLogPath(path, config.LegacyProfile))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !strings.Contains(string(data), `"msg":"command failed"`) ||
		!strings.Contains(string(data), `"error_category":"other"`) ||
		!strings.Contains(string(data), "initialize frontend client") {
		t.Fatalf("unexpected file log: %s", data)
	}
}

func TestErrorTextRedactsDSN(t *testing.T) {
	for _, tc := range []struct{ dsn, secret string }{
		{"postgres://km:s3cr%21t@db.example/km", "s3cr!t"},
		{"host=db.example user=km password='s3cret' dbname=km", "s3cret"},
		{"km:s3cret@tcp(db.example:3306)/km", "s3cret"},
	} {
		err := fmt.Errorf("open %s: connection refused (password %s)", tc.dsn, tc.secret)
		got := errorText(err, tc.dsn)
		if strings.Contains(got, tc.secret) || strings.Contains(got, tc.dsn) || !strings.Contains(got, "connection refused") {
			t.Errorf("errorText(%q) = %q", tc.dsn, got)
		}
	}
	// a DSN without a password is no secret: a SQLite path stays readable
	if got := errorText(errors.New("open ./keymaster.db: locked"), "./keymaster.db"); got != "open ./keymaster.db: locked" {
		t.Errorf("errorText changed a passwordless DSN: %q", got)
	}
}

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
		_ = reader.Close()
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
	data, err := os.ReadFile(profileLogPath(path, "default"))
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

func TestSessionKnowsTheLogFileInUse(t *testing.T) {
	t.Chdir(t.TempDir())
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	s := &loggingSession{}
	if err := s.configure(0, "km.log", "info", 1); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.close() })
	if want, _ := filepath.Abs("km.log"); s.path != want {
		t.Fatalf("relative path shown as %q, want %q", s.path, want)
	}
	// a directory cannot be opened as the log file
	if err := os.Mkdir("dir.log", 0o700); err != nil {
		t.Fatal(err)
	}
	broken := &loggingSession{}
	if err := broken.configure(0, "dir.log", "info", 1); err != nil {
		t.Fatal(err)
	}
	if broken.path != "" {
		t.Fatalf("unopened log file shown as %q", broken.path)
	}
}
