// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	yaml "gopkg.in/yaml.v3"
)

// RuntimeOS is the runtime OS, exposed for testing.
const RuntimeOS = runtime.GOOS

// Config holds the application's configuration, loaded from file/env/flags.
type Config struct {
	// Database comes from the database flags and environment, which override
	// the profiles, else from the selected profile; it is never saved.
	Database ConfigDatabase `mapstructure:"database" yaml:"database,omitempty"`
	// Remote is the server of the selected profile, in place of a database.
	Remote               ConfigRemote             `mapstructure:"-" yaml:"-"`
	DefaultProfile       string                   `mapstructure:"default_profile" yaml:"default_profile,omitempty"`
	Profiles             map[string]ConfigProfile `mapstructure:"profiles" yaml:"profiles,omitempty"`
	Logging              ConfigLogging            `mapstructure:"logging"`
	Language             string                   `mapstructure:"language"`
	Server               ConfigServer             `mapstructure:"server" yaml:"server,omitempty"`
	Theme                string                   `mapstructure:"theme" yaml:"theme,omitempty"`
	DashboardAuditFilter string                   `mapstructure:"dashboard_audit_filter" yaml:"dashboard_audit_filter"`
	// GUITheme is the graphical interface's theme; "" follows the system.
	GUITheme string `mapstructure:"gui_theme" yaml:"gui_theme,omitempty"`
	// GUIBackground is the pattern behind its pages, "" for none.
	GUIBackground string `mapstructure:"gui_background" yaml:"gui_background,omitempty"`
	// GUIName and GUIAvatar are the name and picture it shows for the user:
	// a built-in one or a file beside the configuration; "" for initials.
	GUIName   string `mapstructure:"gui_name" yaml:"gui_name,omitempty"`
	GUIAvatar string `mapstructure:"gui_avatar" yaml:"gui_avatar,omitempty"`
	// GUIHiddenHints are the hints the user has closed, separated by commas.
	GUIHiddenHints string `mapstructure:"gui_hidden_hints" yaml:"gui_hidden_hints,omitempty"`
	// GUIUnlocked are the patterns the user has found, separated by commas.
	GUIUnlocked string `mapstructure:"gui_unlocked" yaml:"gui_unlocked,omitempty"`
	// GUISound is "on" if its window opens with a sound.
	GUISound string `mapstructure:"gui_sound" yaml:"gui_sound,omitempty"`
	// GUISidebar has "narrow" if its navigation shows only icons, and "open"
	// if it shows names in a small window as well.
	GUISidebar string `mapstructure:"gui_sidebar" yaml:"gui_sidebar,omitempty"`
	// GUIWindow is how large its window was, such as "1280x800", with
	// " maximized" if it filled the screen.
	GUIWindow string `mapstructure:"gui_window" yaml:"gui_window,omitempty"`
}

// ConfigLogging is the logging section of the configuration.
type ConfigLogging struct {
	// Path is the log file: nil for the default location, which the
	// frontend resolves and which is never written to the file, so it can
	// change and does not travel with a roaming profile; "" for no file.
	Path          *string `mapstructure:"path" yaml:"path,omitempty"`
	Level         string  `mapstructure:"level" yaml:"level"`
	RetentionDays int     `mapstructure:"retention_days" yaml:"retention_days"`
}

// ConfigServer is the server section: how "keymaster serve" offers the
// database to other devices.
type ConfigServer struct {
	// Listen is the address, such as ":8443".
	Listen string `mapstructure:"listen" yaml:"listen,omitempty"`
	// Path is a prefix of all addresses, for a proxy that keeps it.
	Path string `mapstructure:"path" yaml:"path,omitempty"`
	// TLS is self, files or off, see [TLSModes].
	TLS     string `mapstructure:"tls" yaml:"tls,omitempty"`
	TLSCert string `mapstructure:"tls_cert" yaml:"tls_cert,omitempty"`
	TLSKey  string `mapstructure:"tls_key" yaml:"tls_key,omitempty"`
	// SecondFactor is required or off.
	SecondFactor string `mapstructure:"second_factor" yaml:"second_factor,omitempty"`
	// RotateAll names the paired devices that may rotate all keys at once.
	RotateAll []string `mapstructure:"rotate_all" yaml:"rotate_all,omitempty"`
	// TrustedNetworks need no second factor; TrustedProxies are believed in
	// X-Forwarded-For.
	TrustedNetworks []string `mapstructure:"trusted_networks" yaml:"trusted_networks,omitempty"`
	TrustedProxies  []string `mapstructure:"trusted_proxies" yaml:"trusted_proxies,omitempty"`
	// KeepChangesDays is how long the audit log keeps old values: 0 for the
	// default of 30 days, negative for not at all.
	KeepChangesDays int `mapstructure:"keep_changes_days" yaml:"keep_changes_days,omitempty"`
	// AdminListen is the address of the admin UI, such as "127.0.0.1:8444";
	// empty for none. AdminURL is where browsers find it, if a proxy is in
	// between.
	AdminListen string `mapstructure:"admin_listen" yaml:"admin_listen,omitempty"`
	AdminURL    string `mapstructure:"admin_url" yaml:"admin_url,omitempty"`
	// AdminPasskeyFile enables the optional WebAuthn credential store.
	AdminPasskeyFile string `mapstructure:"admin_passkey_file" yaml:"admin_passkey_file,omitempty"`
	// Backup is about the backups the server makes by itself.
	Backup ConfigBackup `mapstructure:"backup" yaml:"backup,omitempty"`
}

// ConfigBackup is the server.backup section: none are made without Dir.
type ConfigBackup struct {
	Dir string `mapstructure:"dir" yaml:"dir,omitempty"`
	// Every is a duration such as "24h", the default; Keep is how many stay,
	// 0 for the default of 7.
	Every string `mapstructure:"every" yaml:"every,omitempty"`
	Keep  int    `mapstructure:"keep" yaml:"keep,omitempty"`
}

// TLSModes are how the server encrypts: with a certificate made from its own
// identity, with given files, or not, for a proxy that does.
var TLSModes = []string{"self", "files", "off"}

// ConfigDatabase is the database section of the configuration.
type ConfigDatabase struct {
	Type string `mapstructure:"type"`
	Dsn  string `mapstructure:"dsn"`
}

// ConfigProfile is a named database, or a server that has one, selected with
// --profile.
type ConfigProfile struct {
	// Label is a friendly name to show, "" to show the profile's own.
	Label    string         `mapstructure:"label" yaml:"label,omitempty"`
	Database ConfigDatabase `mapstructure:"database" yaml:"database,omitempty"`
	Server   ConfigRemote   `mapstructure:"server" yaml:"server,omitempty"`
}

// ConfigRemote is a server elsewhere and how this device logs in there.
type ConfigRemote struct {
	URL string `mapstructure:"url" yaml:"url"`
	// Fingerprint is the server's identity, pinned when pairing.
	Fingerprint string `mapstructure:"fingerprint" yaml:"fingerprint"`
	// Identity is the file of this device's SSH key, or "agent".
	Identity string `mapstructure:"identity" yaml:"identity"`
}

// MostLabel is how many characters the label of a profile can have.
const MostLabel = 60

// DatabaseTypes are the database types a profile can use.
var DatabaseTypes = []string{"sqlite", "postgres", "mysql"}

// ValidateProfile reports why a profile cannot be saved under name.
func ValidateProfile(name string, p ConfigProfile) error {
	if !ValidProfileName(name) {
		return fmt.Errorf("invalid profile name %q: use lowercase letters, digits, '-' and '_'", name)
	}
	if utf8.RuneCountInString(p.Label) > MostLabel || strings.ContainsFunc(p.Label, unicode.IsControl) {
		return fmt.Errorf("the label of profile %q has to be one line of at most %d characters", name, MostLabel)
	}
	if p.Server != (ConfigRemote{}) {
		return checkRemote(name, p)
	}
	if !slices.Contains(DatabaseTypes, p.Database.Type) {
		return fmt.Errorf("unknown database type %q (one of %s)", p.Database.Type, strings.Join(DatabaseTypes, ", "))
	}
	if strings.TrimSpace(p.Database.Dsn) == "" {
		return fmt.Errorf("profile %q needs a dsn", name)
	}
	return nil
}

func checkRemote(name string, p ConfigProfile) error {
	switch {
	case p.Database != (ConfigDatabase{}):
		return fmt.Errorf("profile %q has both a database and a server", name)
	case p.Server.URL == "" || p.Server.Fingerprint == "" || p.Server.Identity == "":
		return fmt.Errorf("profile %q needs the url, fingerprint and identity of its server", name)
	}
	return nil
}

// PutProfile adds the profile name, or replaces the profile old ("" adds),
// renaming it if name differs; the default follows a rename.
func (c Config) PutProfile(old, name string, p ConfigProfile) (Config, error) {
	if err := ValidateProfile(name, p); err != nil {
		return c, err
	}
	if _, ok := c.Profiles[old]; old != "" && !ok {
		return c, fmt.Errorf("unknown profile %q", old)
	}
	if _, ok := c.Profiles[name]; ok && name != old {
		return c, fmt.Errorf("a profile %q exists already", name)
	}
	profiles := maps.Clone(c.Profiles)
	if profiles == nil {
		profiles = map[string]ConfigProfile{}
	}
	delete(profiles, old)
	profiles[name] = p
	c.Profiles = profiles
	if old != "" && c.DefaultProfile == old {
		c.DefaultProfile = name
	}
	return c, nil
}

// DeleteProfile removes the profile name, and the default with it. The
// running profile cannot be deleted.
func (c Config) DeleteProfile(name, running string) (Config, error) {
	if _, ok := c.Profiles[name]; !ok {
		return c, fmt.Errorf("unknown profile %q", name)
	}
	if name == running {
		return c, fmt.Errorf("profile %q is in use", name)
	}
	c.Profiles = maps.Clone(c.Profiles)
	delete(c.Profiles, name)
	if c.DefaultProfile == name {
		c.DefaultProfile = ""
	}
	return c, nil
}

// SetDefaultProfile makes name the default profile; "" removes the default.
func (c Config) SetDefaultProfile(name string) (Config, error) {
	if _, ok := c.Profiles[name]; name != "" && !ok {
		return c, fmt.Errorf("unknown profile %q", name)
	}
	c.DefaultProfile = name
	return c, nil
}

// SaveProfiles saves the profiles and the default profile of c with the
// rest of the configuration. On failure nothing changes.
func SaveProfiles(c Config) error {
	profiles := make(map[string]any, len(c.Profiles))
	for name, p := range c.Profiles {
		entry := map[string]any{}
		if p.Server != (ConfigRemote{}) {
			entry["server"] = map[string]any{"url": p.Server.URL, "fingerprint": p.Server.Fingerprint, "identity": p.Server.Identity}
		} else {
			entry["database"] = map[string]any{"type": p.Database.Type, "dsn": p.Database.Dsn}
		}
		if p.Label != "" {
			entry["label"] = p.Label
		}
		profiles[name] = entry
	}
	prevProfiles, prevDefault := viper.Get("profiles"), viper.Get("default_profile")
	viper.Set("profiles", profiles)
	viper.Set("default_profile", c.DefaultProfile)
	if err := Save(); err != nil {
		viper.Set("profiles", prevProfiles)
		viper.Set("default_profile", prevDefault)
		return err
	}
	return nil
}

// LegacyProfile is the profile a config without profiles gets from its
// top-level database section, or from the defaults.
const LegacyProfile = "default"

var profileName = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// ValidProfileName reports whether name can name a profile: lowercase
// letters, digits, '-' and '_', at most 64 characters.
func ValidProfileName(name string) bool { return profileName.MatchString(name) }

// ProfileNames are the configured profile names, sorted.
func (c Config) ProfileNames() []string {
	names := make([]string, 0, len(c.Profiles))
	for name := range c.Profiles {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// ResolveProfile picks the profile to use: requested, else DefaultProfile,
// else the only one. ambiguous reports several profiles and nothing to pick
// one by; the caller asks the user or fails.
func (c Config) ResolveProfile(requested string) (name string, ambiguous bool, err error) {
	names := c.ProfileNames()
	for _, n := range names {
		if !ValidProfileName(n) {
			return "", false, fmt.Errorf("invalid profile name %q: use lowercase letters, digits, '-' and '_'", n)
		}
	}
	if requested == "" {
		requested = c.DefaultProfile
	}
	switch {
	case requested != "":
		name = requested
	case len(names) == 0:
		return "", false, errors.New("no database profiles configured")
	case len(names) == 1:
		name = names[0]
	default:
		return "", true, nil
	}
	p, ok := c.Profiles[name]
	if !ok {
		return "", false, fmt.Errorf("unknown profile %q (profiles: %s)", name, strings.Join(names, ", "))
	}
	if p.Server != (ConfigRemote{}) {
		if err := checkRemote(name, p); err != nil {
			return "", false, err
		}
		return name, false, nil
	}
	if p.Database.Type == "" || p.Database.Dsn == "" {
		return "", false, fmt.Errorf("profile %q needs a database type and dsn", name)
	}
	return name, false, nil
}

// GetConfigPath returns the full path for the configuration file.
func GetConfigPath(system bool) (string, error) {
	var configDir string
	var err error

	if system {
		// System-wide configuration paths
		switch runtime.GOOS {
		case "windows":
			configDir = filepath.Join(os.Getenv("ProgramData"), "Keymaster")
		default: // Linux, macOS, etc.
			configDir = "/etc/keymaster"
		}
	} else {
		// User-specific configuration paths
		// Respect XDG_CONFIG_HOME when set (helps tests and users who set XDG paths on Windows)
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			configDir = filepath.Join(xdg, "keymaster")
		} else {
			configDir, err = os.UserConfigDir()
			if err != nil {
				return "", err
			}
			configDir = filepath.Join(configDir, "keymaster")
		}
	}

	return filepath.Join(configDir, "keymaster.yaml"), nil
}

func LoadConfig[T any](flags *pflag.FlagSet, defaults map[string]any, additionalConfigFilePath *string) (T, error) {
	var c T

	// 1. Set defaults
	for key, value := range defaults {
		viper.SetDefault(key, value)
	}

	// 2. We'll attempt to read explicit candidate files (with .yaml extension)
	// instead of letting Viper search the filesystem. This prevents Viper from
	// accidentally trying to parse non-config files (e.g., a local `keymaster`
	// binary) that happen to exist in the working directory.
	viper.SetConfigType("yaml")

	// 5. Read in the primary config file.
	// If any candidate config file exists but is zero-length, treat it as
	// "not found" to avoid YAML parse errors on empty files. We declare
	// readErr here so it's available in the function's scope for the final return.
	var readErr error

	// Build a list of candidate config file paths to check for zero-length files.
	var candidateFiles []string
	if additionalConfigFilePath != nil {
		candidateFiles = append(candidateFiles, *additionalConfigFilePath)
	} else {
		if userConfigPath, err := GetConfigPath(false); err == nil {
			candidateFiles = append(candidateFiles, userConfigPath)
		}
		if systemConfigPath, err := GetConfigPath(true); err == nil {
			candidateFiles = append(candidateFiles, systemConfigPath)
		}
		candidateFiles = append(candidateFiles, "./keymaster.yaml")
	}

	// Try explicit candidate files in order. If a candidate exists and has
	// non-zero size, tell Viper to use that exact file and read it. If none
	// exist, treat as ConfigFileNotFound.
	foundConfig := false
	for _, p := range candidateFiles {
		// TODO why empty check? this should always be nonempty, or error above -> path doesnt make it to the array
		if p == "" {
			continue
		}
		if fi, err := os.Stat(p); err == nil {
			if fi.Size() == 0 {
				slog.Info("candidate config empty")
				// treat empty as absent
				continue
			}
			// Attempt to read this explicit file
			viper.SetConfigFile(p)
			if rerr := viper.ReadInConfig(); rerr != nil {
				// The caller reports the error; this adds where it came from.
				slog.Info("failed reading config", "path", p, "error", rerr.Error(), "error_category", errcat.Of(rerr))
				// dump candidate info
				slog.Info("candidate config", "size", fi.Size())
				return c, rerr
			}
			foundConfig = true
			readErr = nil
			break
		}
	}
	if !foundConfig {
		readErr = viper.ConfigFileNotFoundError{}
	}

	// 6. For backward compatibility, check for and merge `.keymaster.yaml` in the current directory.
	mergeLegacyConfig(viper.GetViper())

	// If a config file was successfully read/merged, log it for easier debugging.
	used := viper.ConfigFileUsed()
	if used != "" {
		slog.Info("using config")
	} else {
		// If none was used, check whether any candidate existed but was zero-length
		// (helpful for debugging cases where an empty file causes defaults to be used).
		foundEmpty := ""
		for _, p := range candidateFiles {
			if p == "" {
				continue
			}
			if fi, err := os.Stat(p); err == nil {
				if fi.Size() == 0 {
					foundEmpty = p
					break
				}
			}
		}
		if foundEmpty != "" {
			slog.Info("using config none, found zero-length config")
		} else {
			slog.Info("using config none (defaults)")
		}
	}

	if err := adoptLegacyDatabase(viper.GetViper()); err != nil {
		return c, err
	}

	// 7. Read from environment variables
	viper.AutomaticEnv()
	viper.AllowEmptyEnv(true)
	viper.SetEnvPrefix("keymaster")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// cli
	// TODO: consider whether flag/env parsing should run earlier for special
	// cases (e.g., test harnesses or explicit pre-processing). Current flow
	// binds CLI flags here and then unmarshals into the config object.
	var bindErr error
	flags.VisitAll(func(f *pflag.Flag) {
		// "profile add --server" is an address, not the section
		if f.Name != "server" && bindErr == nil {
			bindErr = viper.BindPFlag(f.Name, f)
		}
	})
	if bindErr != nil {
		return c, bindErr
	}

	// parse config
	if err := viper.Unmarshal(&c); err != nil {
		slog.Error("failed to decode configuration")
		return c, err
	}

	// Return the readErr (which will be nil or ConfigFileNotFoundError)
	return c, readErr
}

// adoptLegacyDatabase turns the top-level database of a config without
// profiles (the file's, else the defaults) into profile "default". It runs
// before environment and flags are bound, so their overrides stay out of it.
func adoptLegacyDatabase(v *viper.Viper) error {
	if v.InConfig("profiles") {
		if v.InConfig("database") {
			return errors.New("the config has both database and profiles: move database into a profile")
		}
		return nil
	}
	db := map[string]any{"type": v.GetString("database.type"), "dsn": v.GetString("database.dsn")}
	if db["type"] == "" && db["dsn"] == "" {
		return nil
	}
	v.Set("profiles", map[string]any{LegacyProfile: map[string]any{"database": db}})
	return nil
}

// mergeLegacyConfig checks for a `.keymaster.yaml` file in the current directory
// and merges it into the viper configuration if found. This is for backward compatibility.
func mergeLegacyConfig(v *viper.Viper) {
	legacyConfigFile := ".keymaster.yaml"
	if _, err := os.Stat(legacyConfigFile); err == nil {
		// File exists, let's try to merge it.
		previousConfigFile := v.ConfigFileUsed()
		v.SetConfigFile(legacyConfigFile)
		if err := v.MergeInConfig(); err != nil {
			slog.Error("error merging legacy config", "error_category", errcat.Of(err))
		} else {
			slog.Info("using legacy config")
		}
		// Reset the config file path to avoid side effects.
		v.SetConfigFile(previousConfigFile)
	}
}

func WriteConfigFile[T any](c *T, system bool) error {
	path, err := GetConfigPath(system)
	if err != nil {
		return err
	}
	return writeFile(path, c)
}

// serverInFile is the server section as the config file has it: what the
// environment changes for one start, such as switching the second factor off,
// must not stay.
func serverInFile() (s ConfigServer, err error) {
	used := viper.ConfigFileUsed()
	if used == "" {
		return s, nil
	}
	file := viper.New()
	file.SetConfigFile(used)
	file.SetConfigType("yaml")
	if err := file.ReadInConfig(); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return s, fmt.Errorf("failed to read the current config for saving: %w", err)
	}
	return s, file.UnmarshalKey("server", &s)
}

// SavePath is the file [Save] writes: the config file in use, else the
// user configuration.
func SavePath() (string, error) {
	if used := viper.ConfigFileUsed(); used != "" {
		return used, nil
	}
	return GetConfigPath(false)
}

// CanSave tells why [Save] would fail to write its file, without changing it.
func CanSave() error {
	path, err := SavePath()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err == nil {
		return f.Close()
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err = os.CreateTemp(filepath.Dir(path), ".keymaster-*.tmp")
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

// writeFile writes c to path as YAML, creating its directory.
func writeFile(path string, c any) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}

	// Create directory if it doesn't exist
	configDir := filepath.Dir(path)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("could not create config directory %s: %w", configDir, err)
	}

	err = os.WriteFile(path, data, 0600) // Use 0600 for security, as it may contain secrets
	if err != nil {
		return err
	}

	return nil
}

// Save persists the current Viper configuration to [SavePath]. It
// unmarshals the current state into the Config struct to ensure the file
// structure (e.g., nested database keys) is preserved. Databases are saved
// as profiles only, never the overrides in Config.Database.
func Save() error {
	var currentConfig Config
	if err := viper.Unmarshal(&currentConfig); err != nil {
		return fmt.Errorf("failed to unmarshal current config for saving: %w", err)
	}
	currentConfig.Database = ConfigDatabase{}
	// Unmarshal merges the profiles of all layers, which would bring back
	// profiles SaveProfiles deleted; the top layer holds them all
	var profiles map[string]ConfigProfile
	if err := viper.UnmarshalKey("profiles", &profiles); err != nil {
		return fmt.Errorf("failed to unmarshal profiles for saving: %w", err)
	}
	currentConfig.Profiles = profiles
	server, err := serverInFile()
	if err != nil {
		return err
	}
	currentConfig.Server = server
	path, err := SavePath()
	if err != nil {
		return err
	}
	return writeFile(path, &currentConfig)
}

// Remember writes the text value for key, a name on the top level, into the
// file in use and leaves all else in it as it is. [Save] writes what this
// process has read at its start, which would undo what another one has saved
// since. Without a file nothing is written.
func Remember(key, value string) error {
	path, err := SavePath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var file yaml.Node
	if err := yaml.Unmarshal(data, &file); err != nil {
		return err
	}
	if len(file.Content) != 1 || file.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s holds no settings", path)
	}
	top := file.Content[0]
	text := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	found := false
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == key {
			top.Content[i+1], found = text, true
		}
	}
	if !found {
		top.Content = append(top.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, text)
	}
	if err := writeFile(path, &file); err != nil {
		return err
	}
	viper.Set(key, value)
	return nil
}
