// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func TestProfileLogPath(t *testing.T) {
	for _, tt := range []struct{ path, profile, want string }{
		{"/x/keymaster.log", "event", "/x/keymaster.event.log"},
		{"/x/keymaster.log", "", "/x/keymaster.log"},
		{"/x/events.jsonl", "default", "/x/events.default.jsonl"},
		{"/x/keymaster", "event", "/x/keymaster.event"},
		{"", "event", ""},
	} {
		if got := profileLogPath(tt.path, tt.profile); got != tt.want {
			t.Errorf("profileLogPath(%q, %q) = %q, want %q", tt.path, tt.profile, got, tt.want)
		}
	}
}

// profilesConfig writes a config with profiles a and b and returns its path
// and the directory their databases live in.
func profilesConfig(t *testing.T, extra string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	viper.Reset()
	t.Cleanup(viper.Reset)
	content := extra + "logging:\n  path: ''\nprofiles:\n"
	for _, name := range []string{"a", "b"} {
		content += fmt.Sprintf("  %s:\n    database: {type: sqlite, dsn: %q}\n", name, filepath.Join(dir, name+".db"))
	}
	path := filepath.Join(dir, "keymaster.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, dir
}

// runProfiles runs the CLI with a fresh root and reset package commands.
func runProfiles(t *testing.T, args ...string) error {
	t.Helper()
	_, err := runProfilesOutput(t, args...)
	return err
}

// runProfilesOutput is runProfiles with the command's output.
func runProfilesOutput(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return runProfilesInput(t, "", args...)
}

// runProfilesInput is runProfilesOutput with stdin.
func runProfilesInput(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	viper.Reset()
	cfgFile = ""
	root := NewRootCmd()
	resetCommands(root)
	t.Cleanup(func() { resetCommands(root) })
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func TestProfilesCommandLists(t *testing.T) {
	path, _ := profilesConfig(t, "default_profile: a\n")
	out, err := runProfilesOutput(t, "--config", path, "--profile", "b", "profile", "list")
	if err != nil {
		t.Fatal(err)
	}
	want := "NAME  LABEL  TYPE    DEFAULT  SELECTED\na            sqlite  yes      \nb            sqlite           yes\n"
	if out != want {
		t.Fatalf("output:\n%q\nwant:\n%q", out, want)
	}
	if strings.Contains(out, ".db") {
		t.Fatal("profiles shows a DSN")
	}
}

func TestSubcommandWithSeveralProfilesNeedsOne(t *testing.T) {
	path, _ := profilesConfig(t, "")
	err := runProfiles(t, "--config", path, "key", "list")
	if err == nil || !strings.Contains(err.Error(), "profiles: a, b") || !strings.Contains(err.Error(), "--profile") {
		t.Fatalf("err = %v, want the profile list and a --profile hint", err)
	}
	for _, cmd := range []string{"version", "debug"} {
		if err := runProfiles(t, "--config", path, cmd); err != nil {
			t.Fatalf("%s needs no profile: %v", cmd, err)
		}
	}
}

func TestProfileSelection(t *testing.T) {
	for _, tt := range []struct {
		name, extra, env string
		args             []string
		wantProfile      string
		wantDB           string
	}{
		{"flag", "", "", []string{"--profile", "b"}, "b", "b.db"},
		{"environment", "", "b", nil, "b", "b.db"},
		{"default_profile", "default_profile: a\n", "", nil, "a", "a.db"},
		{"flag beats default_profile", "default_profile: a\n", "", []string{"--profile", "b"}, "b", "b.db"},
		{"database flag overrides", "", "", []string{"--profile", "b", "--database.dsn", "OVERRIDE"}, "", "override.db"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path, dir := profilesConfig(t, tt.extra)
			if tt.env != "" {
				t.Setenv("KEYMASTER_PROFILE", tt.env)
			}
			args := []string{"--config", path, "debug"}
			for i, a := range tt.args {
				if a == "OVERRIDE" {
					tt.args[i] = filepath.Join(dir, "override.db")
				}
			}
			if err := runProfiles(t, append(args, tt.args...)...); err != nil {
				t.Fatal(err)
			}
			if activeProfile != tt.wantProfile || appConfig.Database.Dsn != filepath.Join(dir, tt.wantDB) {
				t.Fatalf("profile %q on %q, want %q on %q", activeProfile, appConfig.Database.Dsn, tt.wantProfile, tt.wantDB)
			}
		})
	}
}

func TestTUIAsksForTheProfileAndQuitsWithoutOne(t *testing.T) {
	path, dir := profilesConfig(t, "")
	previous := pickProfile
	t.Cleanup(func() { pickProfile = previous })
	asked := false
	pickProfile = func(*cobra.Command) error { asked = true; return nil }
	if err := runProfiles(t, "--config", path); err != nil {
		t.Fatal(err)
	}
	if !asked {
		t.Fatal("the TUI did not ask for a profile")
	}
	for _, name := range []string{"a.db", "b.db"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s opened without a choice: %v", name, err)
		}
	}
}

func TestUnknownProfileFails(t *testing.T) {
	path, _ := profilesConfig(t, "")
	if err := runProfiles(t, "--config", path, "--profile", "c", "key", "list"); err == nil || !strings.Contains(err.Error(), `unknown profile "c"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestFirstRunWritesADefaultProfile(t *testing.T) {
	path := setupConfig(t, "")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "profiles:\n    default:\n        database:\n            type: sqlite\n            dsn: ./keymaster.db") {
		t.Fatalf("first-run config without a default profile:\n%s", s)
	}
	if strings.HasPrefix(s, "database:") || strings.Contains(s, "\ndatabase:") {
		t.Fatalf("first-run config has a top-level database:\n%s", s)
	}
}

func TestDebugShowsProfileTypesOnly(t *testing.T) {
	input := map[string]any{
		"default_profile": "a",
		"profiles": map[string]any{
			"a": map[string]any{"database": map[string]any{"type": "mysql", "dsn": "secret"}},
		},
	}
	want := map[string]any{
		"default_profile": "a",
		"profiles": map[string]any{
			"a": map[string]any{"database": map[string]any{"type": "mysql", "dsn": debugRedacted}},
		},
	}
	if got := debugSettings(input, ""); !reflect.DeepEqual(got, want) {
		t.Errorf("debug settings = %#v; want %#v", got, want)
	}
}

func TestProfileStoreSavesToTheConfig(t *testing.T) {
	path, dir := profilesConfig(t, "default_profile: b\n")
	if err := runProfiles(t, "--config", path, "--profile", "a", "debug"); err != nil {
		t.Fatal(err)
	}
	s := profileStore()
	if err := s.Delete("a"); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("delete running: %v", err)
	}
	if err := s.Put("", profileEntry{Name: "c", Type: "mysql", DSN: "u@/c"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("a", profileEntry{Name: "main", Type: "sqlite", DSN: filepath.Join(dir, "a.db")}); err != nil || activeProfile != "main" {
		t.Fatalf("rename running: %v, active %q", err, activeProfile)
	}
	if err := s.Delete("main"); err == nil {
		t.Fatal("the renamed running profile is deleted")
	}
	if err := s.Put("main", profileEntry{Name: "a", Type: "sqlite", DSN: filepath.Join(dir, "main.db")}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("b"); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("", profileEntry{Name: "Bad", Type: "sqlite", DSN: "x"}); err == nil {
		t.Fatal("invalid name saved")
	}
	ps, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].Name != "a" || ps[1].Name != "c" || !ps[0].Running || ps[0].Default || ps[1].Default {
		t.Fatalf("profiles: %+v", ps)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	saved := string(data)
	for _, gone := range []string{"b.db", "default_profile", "a.db"} {
		if strings.Contains(saved, gone) {
			t.Fatalf("config still has %q:\n%s", gone, saved)
		}
	}
	if !strings.Contains(saved, "main.db") || !strings.Contains(saved, "u@/c") {
		t.Fatalf("config:\n%s", saved)
	}
}

func TestProfileCommands(t *testing.T) {
	path, _ := profilesConfig(t, "")
	run := func(stdin string, args ...string) string {
		t.Helper()
		out, err := runProfilesInput(t, stdin, append([]string{"--config", path, "profile"}, args...)...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out
	}
	fails := func(want string, args ...string) {
		t.Helper()
		if _, err := runProfilesOutput(t, append([]string{"--config", path, "profile"}, args...)...); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%v: err = %v, want %q", args, err, want)
		}
	}
	if out := run("", "add", "pg", "--type", "postgres", "--dsn", "postgres://u@h/db"); out != "Profile pg added\n" {
		t.Fatalf("add: %q", out)
	}
	run("postgres://u:secret@h/db\n", "set", "pg", "--dsn", "-")
	run("", "set", "pg", "--label", " Summer event ")
	run("", "rename", "pg", "postgres")
	run("", "default", "postgres")
	run("", "delete", "a")
	run("", "set", "b", "--label", "x")
	run("", "set", "b", "--label", "")
	fails("exists already", "add", "b", "--type", "sqlite", "--dsn", "./x.db")
	fails("unknown database type", "add", "x", "--type", "oracle", "--dsn", "x")
	fails("invalid profile name", "add", "Bad", "--type", "sqlite", "--dsn", "x")
	fails("give --label, --type and/or --dsn", "set", "b")
	fails("unknown profile", "delete", "zz")
	fails("give a profile or --none", "default")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{"default_profile: postgres", "postgres:", "postgres://u:secret@h/db", "b.db", "label: Summer event"} {
		if !strings.Contains(s, want) {
			t.Errorf("config misses %q:\n%s", want, s)
		}
	}
	for _, gone := range []string{"a.db", "pg:", "label: x", `label: ""`} {
		if strings.Contains(s, gone) {
			t.Errorf("config still has %q:\n%s", gone, s)
		}
	}
	if out := run("", "default", "--none"); out != "No default profile\n" {
		t.Fatalf("default --none: %q", out)
	}
	if out := run("", "list"); strings.Contains(out, "secret") || !strings.Contains(out, "postgres  Summer event  postgres") {
		t.Fatalf("list:\n%s", out)
	}
}

func TestProfileCommandsRunWithAmbiguousProfiles(t *testing.T) {
	path, _ := profilesConfig(t, "default_profile: gone\n")
	if _, err := runProfilesOutput(t, "--config", path, "profile", "default", "a"); err != nil {
		t.Fatalf("a broken default must be fixable from the CLI: %v", err)
	}
}
