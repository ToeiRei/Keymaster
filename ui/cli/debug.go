// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

// TODO: consider removal: OWNER_APPROVAL_REQUIRED
// Candidate: CLI debug command used for local diagnostics. Confirm owner before deleting.

import (
	"encoding/json"
	"os"
	"strings"

	log "github.com/charmbracelet/log"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

const debugRedacted = "[REDACTED]"

// debugSettings exposes only validated, non-secret configuration values.
func debugSettings(settings map[string]any, prefix string) map[string]any {
	result := make(map[string]any, len(settings))
	for key, value := range settings {
		name := key
		if prefix != "" {
			name = prefix + "." + key
		}
		if nested, ok := value.(map[string]any); ok {
			result[key] = debugSettings(nested, name)
			continue
		}
		result[key] = debugRedacted
		text, ok := value.(string)
		if !ok {
			continue
		}
		switch name {
		case "database.type":
			if text == "sqlite" || text == "postgres" || text == "mysql" {
				result[key] = text
			}
		case "logging.level":
			if text == "debug" || text == "info" || text == "warn" || text == "error" {
				result[key] = text
			}
		case "language":
			if _, ok := i18n.GetAvailableLocales()[text]; ok {
				result[key] = text
			}
		case "dashboard_audit_filter":
			if client.AuditFilter(text).Valid() {
				result[key] = text
			}
		}
	}
	return result
}

var debugCmd = &cobra.Command{
	Use:   "debug",
	Short: "Show redacted debug information about config, env, flags and settings",
	Run: func(cmd *cobra.Command, args []string) {
		log.Info("--- KEYMASTER DEBUG ---")
		// Config file used
		used := viper.ConfigFileUsed()
		if used == "" {
			log.Info("Config file used: none")
		} else {
			log.Infof("Config file used: %s", debugRedacted)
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
			log.Infof("%s = %s (set=%t)", f.Name, debugRedacted, f.Changed)
		})

		// Environment variables of interest
		log.Info("-- environment (KEYMASTER_*, KEYMASTER, CONFIG*) --")
		for _, e := range os.Environ() {
			if strings.HasPrefix(e, "KEYMASTER_") || strings.HasPrefix(e, "KEYMASTER") || strings.HasPrefix(e, "CONFIG") {
				name, _, _ := strings.Cut(e, "=")
				log.Infof("%s=%s", name, debugRedacted)
			}
		}

		log.Infof("PWD=%s", debugRedacted)
		log.Info("--- END DEBUG ---")
	},
}
