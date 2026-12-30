// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli && !noserver

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/server"
)

func TestAMovedServerStartsOnTheNewDatabase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keymaster.yaml")
	old, next := filepath.Join(dir, "old.db"), filepath.Join(dir, "next.db")
	if err := os.WriteFile(path, []byte("profiles:\n  home:\n    database:\n      type: sqlite\n      dsn: '"+old+"'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// reads the config
	if _, err := runProfilesOutput(t, "--config", path, "profile", "list"); err != nil {
		t.Fatal(err)
	}
	c, err := core.Open(config.Config{Database: appConfig.Database}, "test")
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := c.ServerFingerprint(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := moveDatabase(t.Context(), c, "sqlite", old); err == nil {
		t.Error("it moved to itself")
	}
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "home-old") {
		t.Errorf("a failed move changed the config:\n%s", raw)
	}
	for _, dsn := range []string{"", "file:", ":memory:"} {
		if err := moveDatabase(t.Context(), c, "sqlite", dsn); err == nil {
			t.Errorf("it moved to %q", dsn)
		}
	}
	// the next start may be from another folder
	t.Chdir(dir)
	if err := moveDatabase(t.Context(), c, "sqlite", "file:next.db"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := c.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	// what the next start reads
	if _, err := runProfilesOutput(t, "--config", path, "profile", "list"); err != nil {
		t.Fatal(err)
	}
	if activeProfile != "home" || appConfig.Database.Dsn != "file:"+filepath.ToSlash(next) || appConfig.Profiles["home-old"].Database.Dsn != old {
		t.Fatalf("profile %q on %q, all: %+v", activeProfile, appConfig.Database.Dsn, appConfig.Profiles)
	}
	c, err = core.Open(config.Config{Database: appConfig.Database}, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(context.Background()) }()
	if now, err := c.ServerFingerprint(t.Context()); err != nil || now != fingerprint {
		t.Errorf("the server is %s, was %s, %v", now, fingerprint, err)
	}
}

func TestServerName(t *testing.T) {
	profile, dbType := activeProfile, appConfig.Database.Type
	t.Cleanup(func() { activeProfile, appConfig.Database.Type = profile, dbType })
	host, _ := os.Hostname()

	activeProfile, appConfig.Database.Type = "homelab", "postgres"
	if got := serverName(true); got != "homelab" {
		t.Errorf("in a container: %q", got)
	}
	if got := serverName(false); got != host {
		t.Errorf("on a machine: %q, want %q", got, host)
	}
	activeProfile = ""
	if got := serverName(true); got != "postgres" {
		t.Errorf("without a profile: %q", got)
	}
}

func TestMovedProfiles(t *testing.T) {
	db := func(dsn string) config.ConfigProfile {
		return config.ConfigProfile{Database: config.ConfigDatabase{Type: "sqlite", Dsn: dsn}}
	}
	c := config.Config{Profiles: map[string]config.ConfigProfile{"a": db("1"), "a-old": db("0")}, DefaultProfile: "a-old"}
	next, err := movedProfiles(c, "a", config.ConfigDatabase{Type: "sqlite", Dsn: "2"})
	if err != nil || next.Profiles["a"] != db("2") || next.Profiles["a-old"] != db("0") || next.Profiles["a-old-2"] != db("1") || next.DefaultProfile != "a-old" {
		t.Errorf("%+v, %v", next, err)
	}
	if len(c.Profiles) != 2 {
		t.Errorf("the original changed: %+v", c.Profiles)
	}
	labelled := db("1")
	labelled.Label = "Home"
	next, err = movedProfiles(config.Config{Profiles: map[string]config.ConfigProfile{"a": labelled}}, "a", config.ConfigDatabase{Type: "sqlite", Dsn: "2"})
	if err != nil || next.Profiles["a"].Label != "Home" || next.Profiles["a-old"] != db("1") {
		t.Errorf("the label: %+v, %v", next, err)
	}
	if _, err := movedProfiles(c, "", config.ConfigDatabase{Type: "sqlite", Dsn: "2"}); err == nil {
		t.Error("moved without a profile")
	}
}

func TestWhatNamesTheDatabase(t *testing.T) {
	cmd := func(args ...string) *cobra.Command {
		c := &cobra.Command{}
		applyDefaultFlags(c)
		if err := c.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		return c
	}
	if by := databaseSetBy(cmd()); by != "" {
		t.Errorf("nothing, but %q", by)
	}
	if by := databaseSetBy(cmd("--database.dsn", "x")); by != "--database.dsn" {
		t.Errorf("the flag, but %q", by)
	}
	for _, name := range []string{envDSNFile, "KEYMASTER_DATABASE_TYPE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "x")
			if by := databaseSetBy(cmd()); by != name {
				t.Errorf("found %q", by)
			}
		})
	}
}

func TestTheAdminUIReadsTheLogFile(t *testing.T) {
	if adminLogs("") != nil {
		t.Error("logs without a file")
	}
	path := filepath.Join(t.TempDir(), "keymaster.log")
	read := adminLogs(path)
	if page, err := read(server.LogQuery{Limit: 10}); err != nil || page.Day != "" {
		t.Errorf("before the first entry: %+v, %v", page, err)
	}
	if err := os.WriteFile(path, []byte(`{"time":"2026-01-09T10:00:00Z","level":"INFO","msg":"hello","n":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	page, err := read(server.LogQuery{Limit: 10})
	if err != nil || page.Day != page.Days[0] || len(page.Entries) != 1 || page.Entries[0].Message != "hello" || page.Entries[0].Fields[0] != [2]string{"n", "1"} {
		t.Errorf("%+v, %v", page, err)
	}
}
