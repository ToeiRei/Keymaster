// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

// TODO: consider removal: OWNER_APPROVAL_REQUIRED
// Candidate: CLI debug command used for local diagnostics. Confirm owner before deleting.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	log "github.com/charmbracelet/log"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

const debugRedacted = "[REDACTED]"

// debugHarmless are the settings debug shows as they are, invalid values
// included: that is what it is for. Everything else (the DSN, keys it does
// not know) is redacted, as debug output ends up in bug reports.
var debugHarmless = map[string]bool{
	"database.type":          true,
	"logging.path":           true,
	"logging.level":          true,
	"logging.retention_days": true,
	"language":               true,
	"theme":                  true,
	"dashboard_audit_filter": true,
	"default_profile":        true,
	"profile":                true,
}

// debugHarmlessSetting reports whether debug shows a setting as it is; a
// profile's database type is harmless, its DSN is not.
func debugHarmlessSetting(name string) bool {
	return debugHarmless[name] || strings.HasPrefix(name, "profiles.") && strings.HasSuffix(name, ".database.type")
}

// debugSecretFlag reports whether a flag's value is redacted.
func debugSecretFlag(name string) bool {
	name = strings.ToLower(name)
	for _, secret := range []string{"dsn", "password", "secret", "token"} {
		if strings.Contains(name, secret) {
			return true
		}
	}
	return false
}

// debugEnvSetting is the setting an environment variable sets, or "".
func debugEnvSetting(name string) string {
	for key := range debugHarmless {
		if name == "KEYMASTER_"+strings.ToUpper(strings.ReplaceAll(key, ".", "_")) {
			return key
		}
	}
	return ""
}

// debugSettings shows the harmless settings and redacts the rest.
func debugSettings(settings map[string]any, prefix string) map[string]any {
	result := make(map[string]any, len(settings))
	for key, value := range settings {
		name := key
		if prefix != "" {
			name = prefix + "." + key
		}
		if nested, ok := value.(map[string]any); ok {
			result[key] = debugSettings(nested, name)
		} else if debugHarmlessSetting(name) {
			result[key] = value
		} else {
			result[key] = debugRedacted
		}
	}
	return result
}

// configProblem is why the config could not be read, for debug to show;
// the commands run on defaults meanwhile.
var configProblem error

var debugCmd = &cobra.Command{
	Use:         "debug",
	Short:       "Show debug information about config, env, flags and settings (secrets redacted)",
	Annotations: map[string]string{annotationNoDatabase: "true"},
	Run: func(cmd *cobra.Command, args []string) {
		log.Info("--- KEYMASTER DEBUG ---")
		// Config file used
		used := viper.ConfigFileUsed()
		if used == "" {
			log.Info("Config file used: none")
		} else {
			log.Infof("Config file used: %s", used)
		}
		if configProblem != nil {
			log.Errorf("Config problem (running on defaults): %v", configProblem)
		}
		switch {
		case profileProblem != nil:
			log.Errorf("Profile problem: %v", profileProblem)
		case activeProfile != "":
			log.Infof("Profile: %s (%s)", activeProfile, databaseLabel(appConfig.Database, appConfig.Remote))
		case profileAmbiguous:
			log.Infof("Profile: none selected (profiles: %s)", strings.Join(appConfig.ProfileNames(), ", "))
		default:
			log.Infof("Profile: none, database from flags or environment (%s)", appConfig.Database.Type)
		}

		// Viper settings
		settings := debugSettings(viper.AllSettings(), "")
		b, err := json.MarshalIndent(settings, "", "  ")
		if err != nil {
			log.Errorf("could not marshal viper settings: %v", err)
		} else {
			log.Info("-- viper.AllSettings() --")
			log.Info(string(b))
		}

		// Flags
		log.Info("-- flags --")
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			value := f.Value.String()
			if debugSecretFlag(f.Name) {
				value = debugRedacted
			}
			log.Infof("%s = %s (set=%t)", f.Name, value, f.Changed)
		})

		// Environment variables of interest
		log.Info("-- environment (KEYMASTER_*, KEYMASTER, CONFIG*) --")
		for _, e := range os.Environ() {
			if strings.HasPrefix(e, "KEYMASTER") || strings.HasPrefix(e, "CONFIG") {
				name, value, _ := strings.Cut(e, "=")
				if debugEnvSetting(name) == "" {
					value = debugRedacted
				}
				log.Infof("%s=%s", name, value)
			}
		}

		// a relative SQLite DSN or log path is relative to this
		wd, err := os.Getwd()
		if err != nil {
			wd = fmt.Sprintf("(unknown: %v)", err)
		}
		log.Infof("PWD=%s", wd)
		log.Info("--- END DEBUG ---")
	},
}
