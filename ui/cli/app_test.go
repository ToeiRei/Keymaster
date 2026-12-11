// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/toeirei/keymaster/v2/ui/cli/config"
)

// newTestApp builds a command tree that discovers config files in a fresh
// temporary directory only.
func newTestApp(t *testing.T) *cli.Command {
	t.Helper()
	return NewApp([]string{t.TempDir()})
}

// run runs root with args and returns stdout and stderr together.
func run(t *testing.T, root *cli.Command, stdin string, args ...string) (string, error) {
	t.Helper()
	if len(args) == 0 {
		t.Fatal("tests must give args; no args launches the TUI")
	}
	var out bytes.Buffer
	root.Reader = strings.NewReader(stdin)
	root.Writer = &out
	root.ErrWriter = &out
	root.ExitErrHandler = func(context.Context, *cli.Command, error) {}
	err := root.Run(context.Background(), append([]string{"keymaster"}, args...))
	return out.String(), err
}

// findSubcommand returns the command at path below cmd, or nil.
func findSubcommand(cmd *cli.Command, path ...string) *cli.Command {
	for _, name := range path {
		if cmd = cmd.Command(name); cmd == nil {
			return nil
		}
	}
	return cmd
}

// hasFlag reports whether cmd defines all flags.
func hasFlag(cmd *cli.Command, names ...string) bool {
	for _, name := range names {
		if !slices.ContainsFunc(cmd.Flags, func(f cli.Flag) bool { return slices.Contains(f.Names(), name) }) {
			return false
		}
	}
	return true
}

func writeConfig(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// showSettings runs 'config show' and returns its lines by key.
func showSettings(t *testing.T, root *cli.Command, args ...string) map[string]string {
	t.Helper()
	out, err := run(t, root, "", append([]string{"config", "show"}, args...)...)
	if err != nil {
		t.Fatalf("config show: %v\n%s", err, out)
	}
	got := map[string]string{}
	for line := range strings.Lines(out) {
		if key, rest, ok := strings.Cut(strings.TrimSpace(line), ": "); ok {
			got[key] = rest
		}
	}
	return got
}

func TestPrecedence(t *testing.T) {
	for _, name := range config.DefaultNames {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, name, "database:\n  type: postgres\n  dsn: file-dsn\nlanguage: de\n")
			t.Setenv("KEYMASTER_DATABASE_DSN", "env-dsn")
			t.Setenv("KEYMASTER_LANGUAGE", "fr")

			got := showSettings(t, NewApp([]string{dir}), "--language", "it")
			want := map[string]string{
				"database.type": "postgres  # " + filepath.Join(dir, name),
				"database.dsn":  "env-dsn  # $KEYMASTER_DATABASE_DSN",
				"language":      "it  # command line",
			}
			for k, v := range want {
				if got[k] != v {
					t.Errorf("%s = %q, want %q", k, got[k], v)
				}
			}
		})
	}
}

func TestDefaultsWithoutConfig(t *testing.T) {
	got := showSettings(t, newTestApp(t))
	def := config.Default()
	for k, v := range map[string]string{"database.type": def.Database.Type, "database.dsn": def.Database.Dsn, "language": def.Language} {
		if got[k] != v+"  # default" {
			t.Errorf("%s = %q, want %q", k, got[k], v+"  # default")
		}
	}
}

func TestConfigFlagAnywhere(t *testing.T) {
	p := writeConfig(t, t.TempDir(), "custom.yml", "language: de\n")
	for _, args := range [][]string{{"--config", p, "config", "show"}, {"config", "show", "--config", p}} {
		out, err := run(t, newTestApp(t), "", args...)
		if err != nil || !strings.Contains(out, "language: de  # "+p) {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	t.Setenv("KEYMASTER_CONFIG", p)
	if got := showSettings(t, newTestApp(t)); got["language"] != "de  # "+p {
		t.Fatalf("KEYMASTER_CONFIG: language = %q", got["language"])
	}
}

func TestLegacyOverlay(t *testing.T) {
	dir := t.TempDir()
	main := writeConfig(t, dir, "keymaster.yaml", "language: de\ndatabase:\n  dsn: main.db\n")
	overlay := writeConfig(t, t.TempDir(), ".keymaster.yaml", "database:\n  dsn: overlay.db\n")
	got := showSettings(t, NewApp([]string{dir}, overlay))
	if got["language"] != "de  # "+main || got["database.dsn"] != "overlay.db  # "+overlay {
		t.Fatalf("got %v", got)
	}
}

func TestConfigErrors(t *testing.T) {
	t.Run("unknown key stops the start", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "keymaster.yaml", "databse:\n  dsn: typo.db\n")
		_, err := run(t, NewApp([]string{dir}), "", "account", "list")
		if !errors.Is(err, config.ErrUnknownKey) {
			t.Fatalf("err = %v, want ErrUnknownKey", err)
		}
	})
	t.Run("invalid value stops the start", func(t *testing.T) {
		_, err := run(t, newTestApp(t), "", "account", "list", "--database.type", "oracle")
		if !errors.Is(err, config.ErrInvalid) {
			t.Fatalf("err = %v, want ErrInvalid", err)
		}
	})
	t.Run("missing --config file", func(t *testing.T) {
		_, err := run(t, newTestApp(t), "", "account", "list", "--config", filepath.Join(t.TempDir(), "nope.yaml"))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("err = %v, want ErrNotExist", err)
		}
	})
	t.Run("syntax error falls back to the other layers", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "keymaster.yaml", "language: de\n\tbroken\n")
		dsn := filepath.Join(t.TempDir(), "km.db")
		out, err := run(t, NewApp([]string{dir}), "", "account", "list", "--database.dsn", dsn)
		if err != nil {
			t.Fatalf("account list: %v\n%s", err, out)
		}
	})
	t.Run("config show reports the error", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, "keymaster.yaml", "language: [\n")
		out, err := run(t, NewApp([]string{dir}), "", "config", "show")
		if !errors.Is(err, config.ErrSyntax) || !strings.Contains(out, "language: en  # default") {
			t.Fatalf("err = %v\n%s", err, out)
		}
	})
}

func TestConfigPath(t *testing.T) {
	dir := t.TempDir()
	out, err := run(t, NewApp([]string{dir}), "", "config", "path")
	if err != nil || !strings.Contains(out, "No config file found") || !strings.Contains(out, filepath.Join(dir, "keymaster.yml")) {
		t.Fatalf("err = %v\n%s", err, out)
	}
	p := writeConfig(t, dir, "keymaster.yml", "language: de\n")
	out, err = run(t, NewApp([]string{dir}), "", "config", "path")
	if err != nil || strings.TrimSpace(out) != p {
		t.Fatalf("err = %v\n%s", err, out)
	}
}

func TestConfigInit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	user, err := config.UserPath()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, newTestApp(t), "", "config", "init"); err != nil || !strings.Contains(out, user) {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if _, err := run(t, newTestApp(t), "", "config", "init"); err == nil {
		t.Fatal("init replaced an existing file without --force")
	}
	if _, err := run(t, newTestApp(t), "", "config", "init", "--force"); err != nil {
		t.Fatalf("init --force: %v", err)
	}
	got := showSettings(t, NewApp([]string{filepath.Dir(user)}))
	if got["language"] != "en  # "+user {
		t.Fatalf("language = %q", got["language"])
	}

	custom := filepath.Join(t.TempDir(), "custom.yaml")
	if _, err := run(t, newTestApp(t), "", "config", "init", custom); err != nil {
		t.Fatalf("init file: %v", err)
	}
	if _, err := os.Stat(custom); err != nil {
		t.Fatal(err)
	}
}

func TestNoConfigIsWritten(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dsn := filepath.Join(t.TempDir(), "km.db")
	for _, args := range [][]string{{"debug"}, {"version"}, {"account", "list", "--database.dsn", dsn}} {
		if out, err := run(t, NewApp(config.SearchDirs()), "", args...); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	entries, err := os.ReadDir(xdg)
	if err != nil || len(entries) != 0 {
		t.Fatalf("config dir has %v, err %v", entries, err)
	}
}

func TestSaveLanguage(t *testing.T) {
	dir := t.TempDir()
	p := writeConfig(t, dir, "keymaster.yaml", "# mine\nlanguage: en # keep\n")
	a := &app{loader: config.NewLoader(new(""), []string{dir})}
	if err := a.saveLanguage("de"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil || string(data) != "# mine\nlanguage: de # keep\n" {
		t.Fatalf("got %q, %v", data, err)
	}
}
