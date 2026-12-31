// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	cfg "github.com/toeirei/keymaster/v2/config"
)

func profiles(names ...string) map[string]cfg.ConfigProfile {
	m := map[string]cfg.ConfigProfile{}
	for _, n := range names {
		m[n] = cfg.ConfigProfile{Database: cfg.ConfigDatabase{"sqlite", "./" + n + ".db"}}
	}
	return m
}

func TestResolveProfile(t *testing.T) {
	tests := []struct {
		name      string
		c         cfg.Config
		requested string
		want      string
		ambiguous bool
		errPart   string
	}{
		{"none", cfg.Config{}, "", "", false, "no database profiles"},
		{"only one", cfg.Config{Profiles: profiles("a")}, "", "a", false, ""},
		{"several", cfg.Config{Profiles: profiles("a", "b")}, "", "", true, ""},
		{"default_profile", cfg.Config{DefaultProfile: "b", Profiles: profiles("a", "b")}, "", "b", false, ""},
		{"requested beats default", cfg.Config{DefaultProfile: "b", Profiles: profiles("a", "b")}, "a", "a", false, ""},
		{"unknown lists names", cfg.Config{Profiles: profiles("a", "b")}, "c", "", false, "profiles: a, b"},
		{"unknown default", cfg.Config{DefaultProfile: "x", Profiles: profiles("a")}, "", "", false, `unknown profile "x"`},
		{"invalid name", cfg.Config{Profiles: profiles("a", "Event 1")}, "a", "", false, "invalid profile name"},
		{"incomplete", cfg.Config{Profiles: map[string]cfg.ConfigProfile{"a": {Database: cfg.ConfigDatabase{"sqlite", ""}}}}, "", "", false, "needs a database type and dsn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ambiguous, err := tt.c.ResolveProfile(tt.requested)
			if tt.errPart != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errPart) {
					t.Fatalf("error = %v, want it to contain %q", err, tt.errPart)
				}
				return
			}
			if err != nil || got != tt.want || ambiguous != tt.ambiguous {
				t.Fatalf("got (%q, %v, %v), want (%q, %v, nil)", got, ambiguous, err, tt.want, tt.ambiguous)
			}
		})
	}
}

func TestValidProfileName(t *testing.T) {
	for name, want := range map[string]bool{
		"default": true, "event-2027": true, "my_db": true, "a": true,
		"": false, "Event": false, "a b": false, "a.b": false, "../x": false,
		strings.Repeat("a", 64): true, strings.Repeat("a", 65): false,
	} {
		if got := cfg.ValidProfileName(name); got != want {
			t.Errorf("ValidProfileName(%q) = %v, want %v", name, got, want)
		}
	}
}

func loadFile(t *testing.T, yaml string) (cfg.Config, error) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	path := filepath.Join(tmp, "keymaster.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	resetViper()
	t.Cleanup(resetViper)
	defaults := map[string]any{"database.type": "sqlite", "database.dsn": "./keymaster.db", "language": "en"}
	return cfg.LoadConfig[cfg.Config](pflag.NewFlagSet("test", pflag.ContinueOnError), defaults, &path)
}

func TestLoadConfig_LegacyDatabaseBecomesDefaultProfile(t *testing.T) {
	got, err := loadFile(t, "database:\n  type: postgres\n  dsn: postgresql://u@/db\n")
	if err != nil {
		t.Fatal(err)
	}
	want := cfg.ConfigDatabase{"postgres", "postgresql://u@/db"}
	if p, ok := got.Profiles[cfg.LegacyProfile]; !ok || p.Database != want || len(got.Profiles) != 1 {
		t.Fatalf("profiles = %+v, want only default = %+v", got.Profiles, want)
	}
}

func TestLoadConfig_NoDatabaseGetsDefaultProfileFromDefaults(t *testing.T) {
	got, err := loadFile(t, "language: de\n")
	if err != nil {
		t.Fatal(err)
	}
	if p := got.Profiles[cfg.LegacyProfile]; p.Database != (cfg.ConfigDatabase{"sqlite", "./keymaster.db"}) {
		t.Fatalf("profiles = %+v, want default from the defaults", got.Profiles)
	}
}

func TestLoadConfig_Profiles(t *testing.T) {
	got, err := loadFile(t, "default_profile: b\nprofiles:\n  a:\n    database: {type: sqlite, dsn: ./a.db}\n  b:\n    database: {type: mysql, dsn: u@/b}\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.DefaultProfile != "b" || len(got.Profiles) != 2 || got.Profiles["b"].Database != (cfg.ConfigDatabase{"mysql", "u@/b"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestLoadConfig_DatabaseAndProfilesIsAnError(t *testing.T) {
	_, err := loadFile(t, "database: {type: sqlite, dsn: ./x.db}\nprofiles:\n  a:\n    database: {type: sqlite, dsn: ./a.db}\n")
	if err == nil || !strings.Contains(err.Error(), "move database into a profile") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadConfig_EnvOverrideStaysOutOfProfiles(t *testing.T) {
	t.Setenv("KEYMASTER_DATABASE_DSN", "./override.db")
	got, err := loadFile(t, "database: {type: sqlite, dsn: ./legacy.db}\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.Database.Dsn != "./override.db" {
		t.Fatalf("Database.Dsn = %q, want the override", got.Database.Dsn)
	}
	if dsn := got.Profiles[cfg.LegacyProfile].Database.Dsn; dsn != "./legacy.db" {
		t.Fatalf("default profile dsn = %q, want ./legacy.db", dsn)
	}
}

func TestSave_WritesProfilesNotDatabase(t *testing.T) {
	if _, err := loadFile(t, "database: {type: sqlite, dsn: ./legacy.db}\n"); err != nil {
		t.Fatal(err)
	}
	viper.Set("database.dsn", "./selected.db") // like a flag or a selected profile
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	path := viper.ConfigFileUsed()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "profiles:") || !strings.Contains(s, "./legacy.db") {
		t.Fatalf("legacy database not saved as profile:\n%s", s)
	}
	if strings.Contains(s, "selected.db") || strings.HasPrefix(s, "database:") || strings.Contains(s, "\ndatabase:") {
		t.Fatalf("top-level database saved:\n%s", s)
	}
}

func TestSave_WritesTheFileInUse(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "xdg"))
	path := filepath.Join(tmp, "custom.yaml")
	if err := os.WriteFile(path, []byte("language: en\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetViper()
	t.Cleanup(resetViper)
	if _, err := cfg.LoadConfig[cfg.Config](pflag.NewFlagSet("test", pflag.ContinueOnError), nil, &path); err != nil {
		t.Fatal(err)
	}
	if got, err := cfg.SavePath(); err != nil || got != path {
		t.Fatalf("SavePath = %q, %v; want %q", got, err, path)
	}
	viper.Set("language", "de")
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "language: de") {
		t.Fatalf("file in use = %q, %v", data, err)
	}
	user, err := cfg.GetConfigPath(false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(user); !os.IsNotExist(err) {
		t.Fatalf("user config written: %v", err)
	}
}

func TestSave_KeepsTheServerSectionOfTheFile(t *testing.T) {
	t.Setenv("KEYMASTER_SERVER_SECOND_FACTOR", "off")
	t.Setenv("KEYMASTER_SERVER_TRUSTED_NETWORKS", "10.0.0.0/8,192.168.1.0/24")
	path := filepath.Join(t.TempDir(), "keymaster.yaml")
	if err := os.WriteFile(path, []byte("server:\n  listen: :9443\n  trusted_networks: [172.16.0.0/12]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetViper()
	t.Cleanup(resetViper)
	defaults := map[string]any{"server.second_factor": "", "server.trusted_networks": []string{}}
	got, err := cfg.LoadConfig[cfg.Config](pflag.NewFlagSet("test", pflag.ContinueOnError), defaults, &path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Server.SecondFactor != "off" || len(got.Server.TrustedNetworks) != 2 || got.Server.Listen != ":9443" {
		t.Fatalf("loaded %+v", got.Server)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); strings.Contains(s, "off") || strings.Contains(s, "10.0.0.0") || !strings.Contains(s, "172.16.0.0/12") || !strings.Contains(s, ":9443") {
		t.Fatalf("saved:\n%s", s)
	}
}

func TestServerProfiles(t *testing.T) {
	got, err := loadFile(t, "profiles:\n  home:\n    server: {url: 'https://keys.example.net', fingerprint: 'SHA256:x', identity: agent}\n")
	if err != nil {
		t.Fatal(err)
	}
	home := got.Profiles["home"]
	if home.Server != (cfg.ConfigRemote{"https://keys.example.net", "SHA256:x", "agent"}) {
		t.Fatalf("loaded %+v", home)
	}
	if name, _, err := got.ResolveProfile("home"); name != "home" || err != nil {
		t.Errorf("resolve: %q, %v", name, err)
	}
	for want, p := range map[string]cfg.ConfigProfile{
		"needs the url": {Server: cfg.ConfigRemote{URL: "https://x", Identity: "agent"}},
		"both":          {Database: cfg.ConfigDatabase{"sqlite", "./x.db"}, Server: home.Server},
	} {
		if _, err := got.PutProfile("", "bad", p); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("put: %v, want %s", err, want)
		}
		got.Profiles["bad"] = p
		if _, _, err := got.ResolveProfile("bad"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("resolve: %v, want %s", err, want)
		}
		delete(got.Profiles, "bad")
	}
}

// Another process may have saved since this one started, and people write into
// the file as well: only the one value changes.
func TestRememberChangesOneValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.yaml")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("language: en\n")
	resetViper()
	t.Cleanup(resetViper)
	if _, err := cfg.LoadConfig[cfg.Config](pflag.NewFlagSet("test", pflag.ContinueOnError), nil, &path); err != nil {
		t.Fatal(err)
	}
	write("# mine\nlanguage: de # since then\nunknown: 1\n")
	for _, size := range []string{"1280x800", "1000x700 maximized"} {
		if err := cfg.Remember("gui_window", size); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if want := "# mine\nlanguage: de # since then\nunknown: 1\ngui_window: " + size + "\n"; err != nil || string(data) != want {
			t.Fatalf("file = %q, %v; want %q", data, err, want)
		}
	}
	for _, broken := range []string{"", "a: [", "- a\n"} {
		write(broken)
		if err := cfg.Remember("gui_window", "1x1"); err == nil {
			t.Errorf("%q: no error", broken)
		}
		if data, _ := os.ReadFile(path); string(data) != broken {
			t.Errorf("%q became %q", broken, data)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Remember("gui_window", "1x1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a file was written: %v", err)
	}
}
