// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build noserver && !nocli

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientOnlyTellsHowToGetAServer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keymaster.yaml")
	if err := os.WriteFile(path, []byte("logging: {path: ''}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, args := range [][]string{{"account", "list"}, {"device", "list"}} {
		if err := runProfiles(t, append([]string{"--config", path}, args...)...); err == nil || !strings.Contains(err.Error(), "profile add") {
			t.Errorf("%v without a server: %v", args, err)
		}
	}
}

func TestClientOnlyRefusesDatabaseProfiles(t *testing.T) {
	path, dir := profilesConfig(t, "default_profile: a\n")
	if err := runProfiles(t, "--config", path, "account", "list"); err == nil || !strings.Contains(err.Error(), "full build") {
		t.Errorf("a database profile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.db")); err == nil {
		t.Error("it made a database")
	}
	// they stay in the config, which another build may share
	if out, err := runProfilesOutput(t, "--config", path, "profile", "list"); err != nil || !strings.Contains(out, "sqlite") {
		t.Errorf("list: %v\n%s", err, out)
	}
}

func TestClientOnlyHasNoDatabaseCommands(t *testing.T) {
	root := NewRootCmd()
	for _, name := range []string{"serve", "migrate", "backend"} {
		if findSubcommand(root, name) != nil {
			t.Errorf("%s is there", name)
		}
	}
	if types := profileStore().Types; len(types) != 1 || types[0] != serverType {
		t.Errorf("profile types %v", types)
	}
	if !strings.Contains(versionLine(), "client only") {
		t.Error(versionLine())
	}
}
