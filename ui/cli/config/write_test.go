// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/toeirei/keymaster/v2/ui/cli/config"
)

func read(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWriteRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", config.FileName)
	if err := config.Write(p, config.Default()); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, p), "database:\n  type: sqlite\n  dsn: ./keymaster.db\nlanguage: en\ndashboard_audit_filter: notable\n"; got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	got, err := lookup(t, config.NewLoader(&p, nil), "database.type", "database.dsn", "language", "dashboard_audit_filter")
	if err != nil {
		t.Fatal(err)
	}
	if got["database.type"] != "sqlite" || got["database.dsn"] != "./keymaster.db" || got["language"] != "en" || got["dashboard_audit_filter"] != "notable" {
		t.Fatalf("got %v", got)
	}
}

func TestUpdateKeepsFileValues(t *testing.T) {
	p := write(t, t.TempDir(), "keymaster.yaml", "# my config\ndatabase:\n  type: sqlite # local\n  dsn: ./km.db\nlanguage: en\n")
	if err := config.Update(p, func(c *config.Config) { c.Language = "de" }); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, p), "database:\n  type: sqlite\n  dsn: ./km.db\nlanguage: de\n"; got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestUpdateCreatesFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "new", "keymaster.yaml")
	if err := config.Update(p, func(c *config.Config) { c.Language = "de" }); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, p), "language: de\n"; got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestUpdateRejectsInvalidFile(t *testing.T) {
	for name, content := range map[string]string{"shape": "database: sqlite\n", "unknown key": "colour: red\n"} {
		p := write(t, t.TempDir(), "keymaster.yaml", content)
		if err := config.Update(p, func(c *config.Config) { c.Language = "de" }); !errors.Is(err, config.ErrSyntax) {
			t.Fatalf("%s: err = %v, want ErrSyntax", name, err)
		}
		if got := read(t, p); got != content {
			t.Fatalf("%s: file changed to %q", name, got)
		}
	}
}
