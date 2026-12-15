// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	yaml "gopkg.in/yaml.v3"
)

// RuntimeOS is the runtime OS, exposed for testing.
const RuntimeOS = runtime.GOOS

// Config holds the application's configuration, loaded from file/env/flags.
type Config struct {
	Database             ConfigDatabase `mapstructure:"database"`
	Logging              ConfigLogging  `mapstructure:"logging"`
	Language             string         `mapstructure:"language"`
	Theme                string         `mapstructure:"theme" yaml:"theme,omitempty"`
	DashboardAuditFilter string         `mapstructure:"dashboard_audit_filter" yaml:"dashboard_audit_filter"`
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

// ConfigDatabase is the database section of the configuration.
type ConfigDatabase struct {
	Type string `mapstructure:"type"`
	Dsn  string `mapstructure:"dsn"`
}

// GetConfigPath returns the path of the user's configuration file.
func GetConfigPath() (string, error) {
	// XDG_CONFIG_HOME is honored on every OS (helps tests and XDG users on Windows).
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		var err error
		if configDir, err = os.UserConfigDir(); err != nil {
			return "", err
		}
	}
	return filepath.Join(configDir, "keymaster", "keymaster.yaml"), nil
}

// systemConfigPath is where earlier versions read a configuration shared by
// all users, which is no longer read; "" if there is none on this OS.
var systemConfigPath = func() string {
	if runtime.GOOS != "windows" {
		return "/etc/keymaster/keymaster.yaml"
	}
	if programData := os.Getenv("ProgramData"); programData != "" {
		return filepath.Join(programData, "Keymaster", "keymaster.yaml")
	}
	return ""
}

// checkNoSystemConfig refuses to start on a shared configuration that
// earlier versions would have used: it can hold the database credentials,
// and anyone able to read them can read every system key.
func checkNoSystemConfig(userConfigPath string) error {
	system := systemConfigPath()
	if system == "" {
		return nil
	}
	if _, err := os.Stat(userConfigPath); err == nil {
		return nil
	}
	if fi, err := os.Stat(system); err != nil || fi.Size() == 0 {
		return nil
	}
	return fmt.Errorf("keymaster no longer reads the shared configuration %s, as everyone who can read it can open the database: copy it to %s, make it readable only by you, and remove the shared one", system, userConfigPath)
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
		if userConfigPath, err := GetConfigPath(); err == nil {
			if err := checkNoSystemConfig(userConfigPath); err != nil {
				return c, err
			}
			candidateFiles = append(candidateFiles, userConfigPath)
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

	// 7. Read from environment variables
	viper.AutomaticEnv()
	viper.AllowEmptyEnv(true)
	viper.SetEnvPrefix("keymaster")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// cli
	// TODO: consider whether flag/env parsing should run earlier for special
	// cases (e.g., test harnesses or explicit pre-processing). Current flow
	// binds CLI flags here and then unmarshals into the config object.
	if err := viper.BindPFlags(flags); err != nil {
		return c, err
	}

	// parse config
	if err := viper.Unmarshal(&c); err != nil {
		slog.Error("failed to decode configuration")
		return c, err
	}

	// Return the readErr (which will be nil or ConfigFileNotFoundError)
	return c, readErr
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

// WriteConfigFile writes c to the user's configuration file.
func WriteConfigFile[T any](c *T) error {
	path, err := GetConfigPath()
	if err != nil {
		return err
	}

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

// Save persists the current Viper configuration to the user's config file.
// It unmarshals the current state into the Config struct to ensure the
// file structure (e.g., nested database keys) is preserved.
func Save() error {
	var currentConfig Config
	if err := viper.Unmarshal(&currentConfig); err != nil {
		return fmt.Errorf("failed to unmarshal current config for saving: %w", err)
	}

	// Write the structured config to the user-specific file.
	return WriteConfigFile(&currentConfig)
}
