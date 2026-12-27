// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that a running frontend can change from one database
// profile to another.

//go:build !noserver

package cli

import (
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
)

func TestClientsChangeTheProfile(t *testing.T) {
	cfg, _ := backendFor(t)
	other, _ := backendFor(t)
	oldConfig, oldProfile := appConfig, activeProfile
	t.Cleanup(func() { appConfig, activeProfile = oldConfig, oldProfile })
	cfg.Profiles = map[string]config.ConfigProfile{
		"a":      {Database: cfg.Database},
		"b":      {Database: other.Database},
		"broken": {Database: config.ConfigDatabase{Type: "sqlite", Dsn: filepath.Join(t.TempDir(), "none", "x.db")}},
	}
	appConfig, activeProfile = cfg, "a"
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	cs, err := openClients(cmd)
	if err != nil {
		t.Fatal(err)
	}
	first := cs.current()
	if err := client.CreateTag(t.Context(), first, client.Tag{Name: "only-in-a"}); err != nil {
		t.Fatal(err)
	}

	b, err := cs.open("b")
	if err != nil {
		t.Fatal(err)
	}
	if tags, err := b.Client.ListTags(t.Context()); len(tags) != 0 || err != nil {
		t.Errorf("tags of b: %v, %v", tags, err)
	}
	if b.Profile != "b" || activeProfile != "b" || cs.current() != b.Client || appConfig.Database != other.Database {
		t.Errorf("after the change: %+v, active %s", b, activeProfile)
	}
	for _, name := range []string{"broken", "unknown"} {
		if _, err := cs.open(name); err == nil {
			t.Errorf("%s opened", name)
		}
		if activeProfile != "b" || cs.current() != b.Client {
			t.Errorf("%s changed the profile to %s", name, activeProfile)
		}
	}
	// the one left stays open for work under way, and is used again
	// under another name too
	appConfig, err = appConfig.PutProfile("a", "office", appConfig.Profiles["a"])
	if err != nil {
		t.Fatal(err)
	}
	if a, err := cs.open("office"); err != nil || a.Client != first {
		t.Errorf("back at a: %v", err)
	}
	if err := cs.close(); err != nil {
		t.Error(err)
	}
}
