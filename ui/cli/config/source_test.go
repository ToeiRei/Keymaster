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

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// lookup declares keys on a loader, checks it and returns the found values.
func lookup(t *testing.T, l *config.Loader, keys ...string) (map[string]string, error) {
	t.Helper()
	l.Declare(keys...)
	if err := l.Check(); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, k := range keys {
		if v, _, ok := l.Lookup(k); ok {
			out[k] = v
		}
	}
	return out, nil
}

//go:fix inline
func TestNestedKeysAndLists(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "keymaster.yaml", "database:\n  type: postgres\n  dsn: host=db\nlanguage: ~\nlist: [a, b]\n")
	got, err := lookup(t, config.NewLoader(new(p), nil), "database.type", "database.dsn", "language", "list")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"database.type": "postgres", "database.dsn": "host=db", "list": "a,b"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestScalarFidelity(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "keymaster.yaml", "a: 1.10\nb: 012\nc: no\nd: 0x1F\ne: 2026-01-02\n")
	got, err := lookup(t, config.NewLoader(new(p), nil), "a", "b", "c", "d", "e")
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"a": "1.10", "b": "012", "c": "no", "d": "0x1F", "e": "2026-01-02"} {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestDiscovery(t *testing.T) {
	t.Run("first directory wins", func(t *testing.T) {
		first, second := t.TempDir(), t.TempDir()
		want := write(t, first, "keymaster.yml", "language: de\n")
		write(t, second, "keymaster.yaml", "language: en\n")
		l := config.NewLoader(new(""), []string{first, second})
		got, err := lookup(t, l, "language")
		if err != nil || got["language"] != "de" || l.File() != want {
			t.Fatalf("got %v, %q, %v", got, l.File(), err)
		}
	})
	t.Run("empty file falls through", func(t *testing.T) {
		first, second := t.TempDir(), t.TempDir()
		write(t, first, "keymaster.yaml", "")
		write(t, second, "keymaster.yaml", "language: en\n")
		got, err := lookup(t, config.NewLoader(new(""), []string{first, second}), "language")
		if err != nil || got["language"] != "en" {
			t.Fatalf("got %v, %v", got, err)
		}
	})
	t.Run("ambiguous", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "keymaster.yaml", "language: de\n")
		write(t, dir, "keymaster.yml", "language: en\n")
		_, err := lookup(t, config.NewLoader(new(""), []string{dir}), "language")
		if !errors.Is(err, config.ErrAmbiguous) {
			t.Fatalf("err = %v, want ErrAmbiguous", err)
		}
	})
	t.Run("no file", func(t *testing.T) {
		l := config.NewLoader(new(""), []string{t.TempDir()})
		got, err := lookup(t, l, "language")
		if err != nil || len(got) != 0 || l.File() != "" {
			t.Fatalf("got %v, %q, %v", got, l.File(), err)
		}
	})
	t.Run("explicit path wins", func(t *testing.T) {
		dir, other := t.TempDir(), t.TempDir()
		write(t, dir, "keymaster.yaml", "language: de\n")
		p := write(t, other, "custom.yml", "language: en\n")
		got, err := lookup(t, config.NewLoader(new(p), []string{dir}), "language")
		if err != nil || got["language"] != "en" {
			t.Fatalf("got %v, %v", got, err)
		}
	})
}

func TestOverlay(t *testing.T) {
	dir := t.TempDir()
	main := write(t, dir, "keymaster.yaml", "database:\n  type: sqlite\n  dsn: main.db\nlanguage: de\n")
	overlay := write(t, dir, ".keymaster.yaml", "database:\n  dsn: overlay.db\nlanguage: ~\n")
	l := config.NewLoader(new(main), nil, overlay, filepath.Join(dir, "missing.yaml"))
	got, err := lookup(t, l, "database.type", "database.dsn", "language")
	if err != nil {
		t.Fatal(err)
	}
	if got["database.type"] != "sqlite" || got["database.dsn"] != "overlay.db" || got["language"] != "de" {
		t.Fatalf("got %v", got)
	}
	if files := l.Files(); len(files) != 2 || l.File() != main {
		t.Fatalf("files = %v, file = %q", files, l.File())
	}
	if _, file, _ := l.Lookup("database.dsn"); file != overlay {
		t.Fatalf("database.dsn read from %q, want %q", file, overlay)
	}
	if _, file, _ := l.Lookup("database.type"); file != main {
		t.Fatalf("database.type read from %q, want %q", file, main)
	}
}

func TestFileErrors(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name string
		path string
		want error
	}{
		{"missing", filepath.Join(dir, "missing.yaml"), os.ErrNotExist},
		{"syntax", write(t, dir, "syntax.yaml", "a: [\n"), config.ErrSyntax},
		{"unknown key", write(t, dir, "unknown.yaml", "language: de\nfoo:\n  bar: 1\n"), config.ErrUnknownKey},
		{"extension", write(t, dir, "config.json", "{}"), config.ErrExtension},
		{"url", "https://example.com/keymaster.yaml", nil}, // any error: only local files
		{"scalar top level", write(t, dir, "scalar.yaml", "hello\n"), config.ErrShape},
		{"list of mappings", write(t, dir, "list.yaml", "language:\n  - a: 1\n"), config.ErrShape},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := lookup(t, config.NewLoader(new(tt.path), nil), "language")
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLoadErrorHidesValues(t *testing.T) {
	p := write(t, t.TempDir(), "keymaster.yaml", "language: de\n\tbad\n")
	l := config.NewLoader(new(p), nil)
	l.Declare("language")
	if _, _, ok := l.Lookup("language"); ok {
		t.Fatal("Lookup found a value in a broken file")
	}
	if err := l.Check(); !errors.Is(err, config.ErrSyntax) {
		t.Fatalf("err = %v, want ErrSyntax", err)
	}
}

func TestEmptyFile(t *testing.T) {
	p := write(t, t.TempDir(), "keymaster.yaml", "")
	got, err := lookup(t, config.NewLoader(new(p), nil), "language")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}
