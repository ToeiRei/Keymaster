// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/ui/tui"
)

// annotationNoDatabase marks commands that run without a database, and so
// without a selected profile.
const annotationNoDatabase = "keymaster/no-database"

// activeProfile is the profile the command runs on; "" when the database
// flags or environment override the profiles.
var activeProfile string

// profileAmbiguous reports several profiles and none selected.
var profileAmbiguous bool

// profileProblem is why no profile could be selected, for debug to show.
var profileProblem error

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

// pickProfile lets the user pick the profile in the TUI. Quitting the picker
// leaves profileAmbiguous set, and the TUI does not start.
var pickProfile = func(cmd *cobra.Command) error {
	choices := make([]tui.ProfileChoice, 0, len(appConfig.Profiles))
	for _, name := range appConfig.ProfileNames() {
		choices = append(choices, tui.ProfileChoice{name, appConfig.Profiles[name].Database.Type})
	}
	prefs := tui.Prefs{appConfig.Language, appConfig.Theme, client.AuditFilter(appConfig.DashboardAuditFilter)}
	name, err := tui.PickProfile(cmd.Context(), choices, prefs)
	if err != nil {
		return fmt.Errorf("pick a profile: %w", err)
	}
	if name != "" {
		profileAmbiguous = false
		useProfile(name)
	}
	return nil
}

// configMu serializes the TUI's changes to the configuration: viper is not
// safe for concurrent use, and the profile list saves from a goroutine.
var configMu sync.Mutex

// profileStore lets the TUI manage the profiles; each change is saved at
// once and applies at the next start.
func profileStore() *tui.ProfileStore {
	save := func(c config.Config, err error) error {
		if err != nil {
			return err
		}
		if err := config.SaveProfiles(c); err != nil {
			return err
		}
		appConfig.Profiles, appConfig.DefaultProfile = c.Profiles, c.DefaultProfile
		return nil
	}
	return &tui.ProfileStore{
		Types: config.DatabaseTypes,
		List: func() ([]tui.Profile, error) {
			configMu.Lock()
			defer configMu.Unlock()
			var ps []tui.Profile
			for _, name := range appConfig.ProfileNames() {
				db := appConfig.Profiles[name].Database
				ps = append(ps, tui.Profile{name, db.Type, db.Dsn, name == appConfig.DefaultProfile, name == activeProfile})
			}
			return ps, nil
		},
		Put: func(old string, p tui.Profile) error {
			configMu.Lock()
			defer configMu.Unlock()
			if err := save(appConfig.PutProfile(old, p.Name, config.ConfigProfile{config.ConfigDatabase{p.Type, p.DSN}})); err != nil {
				return err
			}
			if old != "" && old == activeProfile {
				activeProfile = p.Name
			}
			return nil
		},
		Delete: func(name string) error {
			configMu.Lock()
			defer configMu.Unlock()
			return save(appConfig.DeleteProfile(name, activeProfile))
		},
		SetDefault: func(name string) error {
			configMu.Lock()
			defer configMu.Unlock()
			return save(appConfig.SetDefaultProfile(name))
		},
	}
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

// profilesCmd lists the profiles of the config.
var profilesCmd = &cobra.Command{
	Use:   "profiles",
	Short: "List the database profiles of the config",
	Long: `Each profile in the config names a database. Commands use the one given
with --profile or KEYMASTER_PROFILE, else default_profile, else the only one;
the TUI asks when several are left. The list shows no DSNs.`,
	Args:        cobra.NoArgs,
	Annotations: map[string]string{annotationNoDatabase: "true"},
	RunE: func(cmd *cobra.Command, args []string) error {
		return listProfiles(cmd.OutOrStdout())
	},
}

// listProfiles prints the profiles with their database type and which one
// is the default and which one the command line selects.
func listProfiles(out io.Writer) error {
	names := appConfig.ProfileNames()
	if len(names) == 0 {
		_, _ = fmt.Fprintln(out, "No profiles found.")
		return nil
	}
	mark := func(b bool) string {
		if b {
			return "yes"
		}
		return ""
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tTYPE\tDEFAULT\tSELECTED")
	for _, name := range names {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", name, appConfig.Profiles[name].Database.Type,
			mark(name == appConfig.DefaultProfile), mark(name == activeProfile))
	}
	return w.Flush()
}

// errProfileAmbiguous is the error for several profiles and none selected.
func errProfileAmbiguous() error {
	return fmt.Errorf("several profiles and none selected: pass --profile or set default_profile (profiles: %s)",
		strings.Join(appConfig.ProfileNames(), ", "))
}
