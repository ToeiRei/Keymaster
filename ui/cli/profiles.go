// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// annotationNoDatabase marks commands that run without a database, and so
// without a selected profile.
const annotationNoDatabase = "keymaster/no-database"

// activeProfile is the profile the command runs on; "" when the database
// flags or environment override the profiles.
var activeProfile string

// profileAmbiguous reports several profiles and none selected.
var profileAmbiguous bool

// selectProfile puts the selected profile's database into appConfig. With
// several profiles and none selected it sets profileAmbiguous instead.
// Only appConfig changes, never viper: config.Save writes viper's state.
func selectProfile(cmd *cobra.Command) error {
	activeProfile, profileAmbiguous = "", false
	if databaseOverridden(cmd) {
		return nil
	}
	name, ambiguous, err := appConfig.ResolveProfile(viper.GetString("profile"))
	if err != nil {
		return err
	}
	if ambiguous {
		profileAmbiguous = true
		return nil
	}
	useProfile(name)
	return nil
}

// useProfile makes name the active profile.
func useProfile(name string) {
	activeProfile = name
	appConfig.Database = appConfig.Profiles[name].Database
}

// databaseOverridden reports whether the database flags or environment name
// the database, which overrides the profiles.
func databaseOverridden(cmd *cobra.Command) bool {
	for _, key := range []string{"database.type", "database.dsn"} {
		if f := cmd.Flags().Lookup(key); f != nil && f.Changed {
			return true
		}
		if _, ok := os.LookupEnv("KEYMASTER_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))); ok {
			return true
		}
	}
	return false
}

// needsDatabase reports whether c opens the database.
func needsDatabase(c *cobra.Command) bool {
	for p := c; p != nil; p = p.Parent() {
		if p.Annotations[annotationNoDatabase] == "true" {
			return false
		}
		if name := p.Name(); name == "help" || name == "completion" || strings.HasPrefix(name, "__complete") {
			return false
		}
	}
	return true
}

// errProfileAmbiguous is the error for several profiles and none selected.
func errProfileAmbiguous() error {
	return fmt.Errorf("several profiles and none selected: pass --profile or set default_profile (profiles: %s)",
		strings.Join(appConfig.ProfileNames(), ", "))
}
