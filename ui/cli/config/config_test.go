// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package config_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/toeirei/keymaster/v2/ui/cli/config"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*config.Config)
		valid  bool
	}{
		{"default", func(*config.Config) {}, true},
		{"postgres", func(c *config.Config) { c.Database.Type = "postgres" }, true},
		{"unknown type", func(c *config.Config) { c.Database.Type = "oracle" }, false},
		{"empty dsn", func(c *config.Config) { c.Database.Dsn = "" }, false},
		{"empty language", func(c *config.Config) { c.Language = "" }, false},
		{"unknown audit filter", func(c *config.Config) { c.DashboardAuditFilter = "some" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := config.Default()
			tt.modify(&c)
			err := c.Validate()
			if tt.valid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.valid && !errors.Is(err, config.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestPaths(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	p, err := config.UserPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(xdg, "keymaster", config.FileName); p != want {
		t.Fatalf("UserPath = %q, want %q", p, want)
	}
	dirs := config.SearchDirs()
	if len(dirs) != 3 || dirs[2] != "." {
		t.Fatalf("SearchDirs = %v", dirs)
	}
}
