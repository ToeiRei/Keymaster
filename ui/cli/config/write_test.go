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

func TestSetKeepsCommentsAndKeys(t *testing.T) {
	p := write(t, t.TempDir(), "keymaster.yaml", "# my config\ndatabase:\n  type: sqlite # local\n  dsn: ./km.db\nlanguage: en\n")
	if err := config.Set(p, "language", "de"); err != nil {
		t.Fatal(err)
	}
	want := "# my config\ndatabase:\n  type: sqlite # local\n  dsn: ./km.db\nlanguage: de\n"
	if got := read(t, p); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSetCreatesFileAndKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "new", "keymaster.yaml")
	if err := config.Set(p, "database.dsn", "x.db"); err != nil {
		t.Fatal(err)
	}
	if err := config.Set(p, "language", "de"); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, p), "database:\n  dsn: x.db\nlanguage: de\n"; got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSetRejectsNonMapping(t *testing.T) {
	p := write(t, t.TempDir(), "keymaster.yaml", "database: sqlite\n")
	if err := config.Set(p, "database.type", "postgres"); !errors.Is(err, config.ErrShape) {
		t.Fatalf("err = %v, want ErrShape", err)
	}
}
