// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"
	cfg "github.com/toeirei/keymaster/v2/config"
)

// TestMain keeps a shared configuration on the test machine out of the tests.
func TestMain(m *testing.M) {
	restore := cfg.SetSystemConfigPath("")
	code := m.Run()
	restore()
	os.Exit(code)
}

// sharedConfig gives t a user config dir without a config, and a shared
// configuration holding database credentials.
func sharedConfig(t *testing.T) (system, user string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "user"))
	system = filepath.Join(tmp, "etc", "keymaster.yaml")
	if err := os.MkdirAll(filepath.Dir(system), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(system, []byte("database:\n  type: postgres\n  dsn: postgresql://shared@/fleet\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cfg.SetSystemConfigPath(system))
	user, err := cfg.GetConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	resetViper()
	t.Cleanup(resetViper)
	return system, user
}

func loadDefaults(path *string) (cfg.Config, error) {
	defaults := map[string]any{"database.type": "sqlite", "database.dsn": "./keymaster.db"}
	return cfg.LoadConfig[cfg.Config](pflag.NewFlagSet("test", pflag.ContinueOnError), defaults, path)
}

// TestLoadConfig_RefusesTheSharedConfig checks that a user without a config
// of their own is not connected to the database of a shared one, and is told
// where to move it.
func TestLoadConfig_RefusesTheSharedConfig(t *testing.T) {
	system, user := sharedConfig(t)
	got, err := loadDefaults(nil)
	if err == nil {
		t.Fatalf("loaded the shared configuration: %+v", got.Database)
	}
	if !strings.Contains(err.Error(), system) || !strings.Contains(err.Error(), user) {
		t.Errorf("error %q does not name %s and %s", err, system, user)
	}
}

// TestLoadConfig_UserConfigIgnoresTheShared checks that a user config is
// used as before, with the shared one still present.
func TestLoadConfig_UserConfigIgnoresTheShared(t *testing.T) {
	_, user := sharedConfig(t)
	if err := os.MkdirAll(filepath.Dir(user), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(user, []byte("database:\n  type: sqlite\n  dsn: ./mine.db\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadDefaults(nil)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got.Database.Dsn != "./mine.db" {
		t.Errorf("dsn = %q, want the user's ./mine.db", got.Database.Dsn)
	}
}

// TestLoadConfig_ExplicitConfigIgnoresTheShared checks that --config works
// with the shared configuration still present.
func TestLoadConfig_ExplicitConfigIgnoresTheShared(t *testing.T) {
	sharedConfig(t)
	path := filepath.Join(t.TempDir(), "chosen.yaml")
	if err := os.WriteFile(path, []byte("database:\n  type: sqlite\n  dsn: ./chosen.db\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadDefaults(&path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got.Database.Dsn != "./chosen.db" {
		t.Errorf("dsn = %q, want ./chosen.db", got.Database.Dsn)
	}
}
