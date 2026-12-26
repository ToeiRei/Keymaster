// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package config_test

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/viper"
	cfg "github.com/toeirei/keymaster/v2/config"
)

func db(t, dsn string) cfg.ConfigProfile {
	return cfg.ConfigProfile{Database: cfg.ConfigDatabase{t, dsn}}
}

func labelled(label string) cfg.ConfigProfile {
	p := db("sqlite", "./x.db")
	p.Label = label
	return p
}

func TestValidateProfile(t *testing.T) {
	for _, tt := range []struct {
		name    string
		p       cfg.ConfigProfile
		errPart string
	}{
		{"ok", db("postgres", "postgres://x"), ""},
		{"ok", labelled("Sömmer " + strings.Repeat("ö", cfg.MostLabel-7)), ""},
		{"x", labelled(strings.Repeat("ö", cfg.MostLabel+1)), "label"},
		{"x", labelled("two\nlines"), "label"},
		{"Bad Name", db("sqlite", "./x.db"), "invalid profile name"},
		{"x", db("oracle", "./x.db"), `unknown database type "oracle"`},
		{"x", db("sqlite", "  "), "needs a dsn"},
	} {
		err := cfg.ValidateProfile(tt.name, tt.p)
		if (tt.errPart == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tt.errPart) {
			t.Errorf("ValidateProfile(%q, %v) = %v, want %q", tt.name, tt.p, err, tt.errPart)
		}
	}
}

func TestPutProfile(t *testing.T) {
	c := cfg.Config{DefaultProfile: "a", Profiles: profiles("a", "b")}

	added, err := c.PutProfile("", "c", db("mysql", "u@/c"), "")
	if err != nil || len(added.Profiles) != 3 || len(c.Profiles) != 2 {
		t.Fatalf("add: %v, %v (original changed: %v)", err, added.Profiles, len(c.Profiles) != 2)
	}
	if _, err := c.PutProfile("", "b", db("sqlite", "./x.db"), ""); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Fatalf("add over existing: %v", err)
	}
	renamed, err := c.PutProfile("a", "main", db("sqlite", "./a.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := renamed.Profiles["a"]; ok || renamed.DefaultProfile != "main" {
		t.Fatalf("rename: %+v", renamed)
	}
	if _, err := c.PutProfile("a", "b", db("sqlite", "./a.db"), ""); err == nil {
		t.Fatal("rename onto an existing profile succeeded")
	}
	if _, err := c.PutProfile("zz", "zz", db("sqlite", "./a.db"), ""); err == nil {
		t.Fatal("edit of an unknown profile succeeded")
	}
	if _, err := c.PutProfile("b", "x", db("sqlite", "./b.db"), "b"); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("rename running: %v", err)
	}
	edited, err := c.PutProfile("b", "b", db("postgres", "postgres://b"), "b")
	if err != nil || edited.Profiles["b"].Database.Type != "postgres" {
		t.Fatalf("edit: %v, %+v", err, edited.Profiles["b"])
	}
}

func TestDeleteAndDefaultProfile(t *testing.T) {
	c := cfg.Config{DefaultProfile: "a", Profiles: profiles("a", "b")}
	if _, err := c.DeleteProfile("b", "b"); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("delete running: %v", err)
	}
	gone, err := c.DeleteProfile("a", "b")
	if err != nil || len(gone.Profiles) != 1 || gone.DefaultProfile != "" || len(c.Profiles) != 2 {
		t.Fatalf("delete default: %v, %+v", err, gone)
	}
	if _, err := c.SetDefaultProfile("zz"); err == nil {
		t.Fatal("unknown default accepted")
	}
	if d, err := c.SetDefaultProfile(""); err != nil || d.DefaultProfile != "" {
		t.Fatalf("clear default: %v, %q", err, d.DefaultProfile)
	}
}

func TestSaveProfilesDeletesForGood(t *testing.T) {
	got, err := loadFile(t, "default_profile: b\nprofiles:\n  a:\n    database: {type: sqlite, dsn: ./a.db}\n  b:\n    database: {type: sqlite, dsn: ./b.db}\n")
	if err != nil {
		t.Fatal(err)
	}
	if got, err = got.DeleteProfile("b", ""); err != nil {
		t.Fatal(err)
	}
	if err := cfg.SaveProfiles(got); err != nil {
		t.Fatal(err)
	}
	// a later save, e.g. of the language, must not bring b back either
	viper.Set("language", "de")
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(viper.ConfigFileUsed())
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Contains(s, "b.db") || strings.Contains(s, "default_profile") || !strings.Contains(s, "a.db") || !strings.Contains(s, "language: de") {
		t.Fatalf("saved config:\n%s", s)
	}
}
