// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/remote"
	"github.com/toeirei/keymaster/v2/config"
	"golang.org/x/crypto/ssh"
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
	appConfig.Remote = config.ConfigRemote{}
	if databaseOverridden(cmd) {
		return nil
	}
	if !serverBuilt && len(appConfig.Profiles) == 0 {
		_, err := openLocal(cmd.Context(), appConfig)
		return err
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

// profileEntry is a database profile as the frontends manage it.
type profileEntry struct {
	// Type is a database type, or serverType with the address as DSN.
	Name, Type, DSN string
	// Label is a friendly name to show, "" to show Name.
	Label string
	// Identity and Fingerprint are of a server.
	Identity, Fingerprint string
	Default, Running      bool
}

// serverType is the type of the profiles that use a server elsewhere.
const serverType = "server"

// databaseLabel names where the data is: the type of the database, or the
// host of the server.
func databaseLabel(db config.ConfigDatabase, r config.ConfigRemote) string {
	if u, err := url.Parse(r.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return db.Type
}

// databaseType is the type of what the active profile uses. It goes into
// issue reports, so it never names the server.
func databaseType() string {
	if appConfig.Remote != (config.ConfigRemote{}) {
		return serverType
	}
	return appConfig.Database.Type
}

func entryOf(name string, p config.ConfigProfile) profileEntry {
	e := profileEntry{Name: name, Label: p.Label, Type: p.Database.Type, DSN: p.Database.Dsn}
	if p.Server != (config.ConfigRemote{}) {
		e.Type, e.DSN, e.Identity, e.Fingerprint = serverType, p.Server.URL, p.Server.Identity, p.Server.Fingerprint
	}
	return e
}

// profile is the way back of entryOf; it asks a server without fingerprint
// for it.
func (e profileEntry) profile(ctx context.Context) (config.ConfigProfile, error) {
	label := strings.TrimSpace(e.Label)
	if e.Type != serverType {
		return config.ConfigProfile{Label: label, Database: config.ConfigDatabase{e.Type, e.DSN}}, nil
	}
	r, err := checkServer(ctx, config.ConfigRemote{e.DSN, strings.TrimSpace(e.Fingerprint), cmp.Or(strings.TrimSpace(e.Identity), agentIdentity)})
	return config.ConfigProfile{Label: label, Server: r}, err
}

// profileOps reads and saves the profiles for a frontend; each frontend
// adapts it to its own store type.
type profileOps struct {
	Types      []string
	List       func() ([]profileEntry, error)
	Put        func(old string, p profileEntry) error
	Delete     func(name string) error
	SetDefault func(name string) error
}

// profileChoice is a profile offered by the start picker; Label is a friendly
// name to show, "" to show Name.
type profileChoice struct {
	Name, Label, Database string
}

// pickProfile lets the user pick the profile in the interactive frontend.
// Quitting the picker leaves profileAmbiguous set, and the frontend does not
// start.
var pickProfile = func(cmd *cobra.Command) error {
	choices := make([]profileChoice, 0, len(appConfig.Profiles))
	for _, name := range appConfig.ProfileNames() {
		p := appConfig.Profiles[name]
		choices = append(choices, profileChoice{name, p.Label, databaseLabel(p.Database, p.Server)})
	}
	fe := rootFrontend(cmd)
	if fe == nil {
		return errProfileAmbiguous()
	}
	if fe.check != nil {
		if err := fe.check(); err != nil {
			return err
		}
	}
	detachFromExplorer(cmd, fe)
	name, err := fe.pick(cmd.Context(), choices, currentPrefs())
	if err != nil {
		return fmt.Errorf("pick a profile: %w", err)
	}
	if name != "" {
		profileAmbiguous = false
		useProfile(name)
	}
	return nil
}

// configMu serializes the frontends' changes to the configuration: viper is
// not safe for concurrent use, and the profile list saves from a goroutine.
var configMu sync.Mutex

// profileStore lets a frontend manage the profiles; each change is saved at
// once and applies at the next start.
func profileStore() profileOps {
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
	types := []string{serverType}
	if serverBuilt {
		types = append(slices.Clone(config.DatabaseTypes), serverType)
	}
	return profileOps{
		Types: types,
		List: func() ([]profileEntry, error) {
			configMu.Lock()
			defer configMu.Unlock()
			var ps []profileEntry
			for _, name := range appConfig.ProfileNames() {
				p := entryOf(name, appConfig.Profiles[name])
				p.Default, p.Running = name == appConfig.DefaultProfile, name == activeProfile
				ps = append(ps, p)
			}
			return ps, nil
		},
		Put: func(old string, p profileEntry) error {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			profile, err := p.profile(ctx)
			if err != nil {
				return err
			}
			configMu.Lock()
			defer configMu.Unlock()
			if err := save(appConfig.PutProfile(old, p.Name, profile)); err != nil {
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
	appConfig.Database, appConfig.Remote = appConfig.Profiles[name].Database, appConfig.Profiles[name].Server
}

// databaseOverridden reports whether the database flags or environment name
// the database, which overrides the profiles.
func databaseOverridden(cmd *cobra.Command) bool { return databaseSetBy(cmd) != "" }

// databaseSetBy is the flag or variable that overrides the profiles, "" if
// none does.
func databaseSetBy(cmd *cobra.Command) string {
	for _, key := range []string{"database.type", "database.dsn"} {
		if f := cmd.Flags().Lookup(key); f != nil && f.Changed {
			return "--" + key
		}
		env := "KEYMASTER_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
		if _, ok := os.LookupEnv(env); ok {
			return env
		}
	}
	if os.Getenv(envDSNFile) != "" {
		return envDSNFile
	}
	return ""
}

// needsDatabase reports whether c opens the database. The root command does
// only when it starts a frontend; otherwise it prints help.
func needsDatabase(c *cobra.Command) bool {
	if c == c.Root() && rootFrontend(c) == nil {
		return false
	}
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

// noDatabase marks a command that runs without a database.
var noDatabase = map[string]string{annotationNoDatabase: "true"}

// profileCmd is the root command for the database profiles.
var profileCmd = &cobra.Command{
	Use:   "profile",
	Short: "Manage the database profiles of the config (list, add, set, rename, delete, default)",
	Long: `Each profile in the config names a database, or a server started with
'keymaster serve' on another machine. Commands use the one given
with --profile or KEYMASTER_PROFILE, else default_profile, else the only one;
the interactive frontend asks when several are left.

Changes are written to the config file in use and apply to the next command.
Deleting a profile leaves its database as it is. A DSN can hold a password:
pass --dsn - to read it from standard input instead of the command line.`,
	Annotations: noDatabase,
}

var profileListCmd = &cobra.Command{
	Use:         "list",
	Short:       "List the profiles with their database type, without DSNs",
	Args:        cobra.NoArgs,
	Annotations: noDatabase,
	RunE: func(cmd *cobra.Command, args []string) error {
		return listProfiles(cmd.OutOrStdout())
	},
}

var profileAddCmd = &cobra.Command{
	Use:   "add <name> (--type <type> --dsn <dsn> | --server <url>)",
	Short: "Add a profile",
	Long: `Adds a profile for a database, or for a server on another machine.

For a server, --identity names the SSH key this device logs in with: a key
file, or 'agent' for the only key of the SSH agent, or agent:SHA256:... for
one of several. The server has to know its public key ('keymaster device add'
there). The command shows the server's fingerprint and asks whether it is the
right one; --fingerprint gives it without asking.`,
	Example:     `  keymaster profile add home --server https://keys.example.net:8443 --identity ~/.ssh/id_ed25519`,
	Args:        cobra.ExactArgs(1),
	Annotations: noDatabase,
	RunE: func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("server") {
			return addServerProfile(cmd, args[0])
		}
		if !cmd.Flags().Changed("type") || !cmd.Flags().Changed("dsn") {
			return errors.New("give --type and --dsn, or --server")
		}
		dbType, _ := cmd.Flags().GetString("type")
		dsn, err := profileDSN(cmd)
		if err != nil {
			return err
		}
		return editProfiles(cmd, "Profile "+args[0]+" added", func(c config.Config) (config.Config, error) {
			return c.PutProfile("", args[0], config.ConfigProfile{Label: profileLabel(cmd), Database: config.ConfigDatabase{dbType, dsn}})
		})
	},
}

var profileSetCmd = &cobra.Command{
	Use:         "set <name>",
	Short:       "Change the label, database type or DSN of a profile",
	Long:        `Changes the label, database type and/or DSN of a profile; a flag that is not given keeps its value.`,
	Args:        cobra.ExactArgs(1),
	Annotations: noDatabase,
	RunE: func(cmd *cobra.Command, args []string) error {
		database := cmd.Flags().Changed("type") || cmd.Flags().Changed("dsn")
		if !database && !cmd.Flags().Changed("label") {
			return errors.New("give --label, --type and/or --dsn")
		}
		p, ok := appConfig.Profiles[args[0]]
		if !ok {
			return fmt.Errorf("unknown profile %q", args[0])
		}
		if database && p.Server != (config.ConfigRemote{}) {
			return errors.New("the profile uses a server; delete it and add it again to change that")
		}
		if cmd.Flags().Changed("label") {
			p.Label = profileLabel(cmd)
		}
		if cmd.Flags().Changed("type") {
			p.Database.Type, _ = cmd.Flags().GetString("type")
		}
		if cmd.Flags().Changed("dsn") {
			dsn, err := profileDSN(cmd)
			if err != nil {
				return err
			}
			p.Database.Dsn = dsn
		}
		return editProfiles(cmd, "Profile "+args[0]+" updated", func(c config.Config) (config.Config, error) {
			return c.PutProfile(args[0], args[0], p)
		})
	},
}

var profileRenameCmd = &cobra.Command{
	Use:         "rename <old> <new>",
	Short:       "Rename a profile; the default follows",
	Args:        cobra.ExactArgs(2),
	Annotations: noDatabase,
	RunE: func(cmd *cobra.Command, args []string) error {
		p, ok := appConfig.Profiles[args[0]]
		if !ok {
			return fmt.Errorf("unknown profile %q", args[0])
		}
		return editProfiles(cmd, "Profile "+args[0]+" renamed to "+args[1], func(c config.Config) (config.Config, error) {
			return c.PutProfile(args[0], args[1], p)
		})
	},
}

var profileDeleteCmd = &cobra.Command{
	Use:         "delete <name>",
	Short:       "Delete a profile; its database is left as it is",
	Args:        cobra.ExactArgs(1),
	Annotations: noDatabase,
	RunE: func(cmd *cobra.Command, args []string) error {
		return editProfiles(cmd, "Profile "+args[0]+" deleted", func(c config.Config) (config.Config, error) {
			return c.DeleteProfile(args[0], "")
		})
	},
}

var profileDefaultCmd = &cobra.Command{
	Use:         "default [<name>]",
	Short:       "Make a profile the default, or remove the default with --none",
	Args:        cobra.MaximumNArgs(1),
	Annotations: noDatabase,
	RunE: func(cmd *cobra.Command, args []string) error {
		none, _ := cmd.Flags().GetBool("none")
		if none == (len(args) == 1) {
			return errors.New("give a profile or --none")
		}
		if none {
			return editProfiles(cmd, "No default profile", func(c config.Config) (config.Config, error) {
				return c.SetDefaultProfile("")
			})
		}
		return editProfiles(cmd, "Default profile: "+args[0], func(c config.Config) (config.Config, error) {
			return c.SetDefaultProfile(args[0])
		})
	},
}

// registerProfileCommands adds the profile subcommands and their flags.
func registerProfileCommands() {
	profileCmd.AddCommand(profileListCmd, profileAddCmd, profileSetCmd, profileRenameCmd, profileDeleteCmd, profileDefaultCmd)
	for _, c := range []*cobra.Command{profileAddCmd, profileSetCmd} {
		if c.Flags().Lookup("type") == nil {
			c.Flags().String("label", "", "Friendly name to show; empty shows the name")
			c.Flags().String("type", "", "Database type: "+strings.Join(config.DatabaseTypes, ", "))
			c.Flags().String("dsn", "", "Database connection string; - reads it from standard input")
		}
	}
	if f := profileAddCmd.Flags(); f.Lookup("server") == nil {
		f.String("server", "", "Address of a server, https://host[:port][/path]")
		f.String("identity", agentIdentity, "SSH key of this device: a file, agent, or agent:<fingerprint>")
		f.String("fingerprint", "", "Fingerprint of the server, to skip the question")
		profileAddCmd.MarkFlagsMutuallyExclusive("server", "type")
		profileAddCmd.MarkFlagsMutuallyExclusive("server", "dsn")
	}
	if profileDefaultCmd.Flags().Lookup("none") == nil {
		profileDefaultCmd.Flags().Bool("none", false, "Remove the default profile")
	}
}

// addServerProfile adds a profile for a server and tells whether it knows
// this device.
func addServerProfile(cmd *cobra.Command, name string) error {
	out, ctx := cmd.OutOrStdout(), cmd.Context()
	var r config.ConfigRemote
	r.URL, _ = cmd.Flags().GetString("server")
	r.Fingerprint, _ = cmd.Flags().GetString("fingerprint")
	r.Identity, _ = cmd.Flags().GetString("identity")
	device, err := deviceKey(r.Identity)
	if err != nil {
		return fmt.Errorf("the key of this device: %w", err)
	}
	if signer, ok := device.(agentSigner); ok && r.Identity == agentIdentity {
		// another key in the agent must not change who this is
		r.Identity += ":" + ssh.FingerprintSHA256(signer.public)
	} else if !strings.HasPrefix(r.Identity, agentIdentity+":") && !strings.HasPrefix(r.Identity, "~/") {
		if r.Identity, err = filepath.Abs(r.Identity); err != nil {
			return err
		}
	}
	r, err = checkServer(ctx, r)
	if found, ok := errors.AsType[unconfirmed](err); ok {
		_, _ = fmt.Fprintf(out, "The server's fingerprint is %s\nIs that what 'keymaster device add' or 'keymaster serve' shows on the server? Type yes: ", found.fingerprint)
		if !strings.EqualFold(newTerminalRequester(ctx, cmd.InOrStdin(), out).readLine(), "yes") {
			return errors.New("not confirmed; no profile was added")
		}
		r.Fingerprint, err = found.fingerprint, nil
	}
	if err != nil {
		return err
	}
	if err := editProfiles(cmd, "Profile "+name+" added", func(c config.Config) (config.Config, error) {
		return c.PutProfile("", name, config.ConfigProfile{Label: profileLabel(cmd), Server: r})
	}); err != nil {
		return err
	}
	c, err := remote.Dial(ctx, r.URL, remote.Options{Referer: cliAuditReferrer(), Login: &remote.Login{Device: device, Server: r.Fingerprint}})
	if errors.Is(err, client.ErrDeviceUnknown) {
		_, err = fmt.Fprintf(out, "The server does not know this device yet. Run there:\n  keymaster device add <name> \"%s\"\n", strings.TrimSpace(string(ssh.MarshalAuthorizedKey(device.PublicKey()))))
		return err
	}
	if err != nil {
		return fmt.Errorf("the profile is saved, but logging in failed: %w", err)
	}
	_, _ = fmt.Fprintln(out, "The server knows this device")
	return c.Close(ctx)
}

// profileLabel is the --label flag.
func profileLabel(cmd *cobra.Command) string {
	label, _ := cmd.Flags().GetString("label")
	return strings.TrimSpace(label)
}

// profileDSN is the --dsn flag, read from standard input for "-".
func profileDSN(cmd *cobra.Command) (string, error) {
	dsn, _ := cmd.Flags().GetString("dsn")
	if dsn != "-" {
		return dsn, nil
	}
	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read the DSN: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// editProfiles applies change to the profiles, saves them and prints done.
// The command itself runs on no database, so no profile is in use.
func editProfiles(cmd *cobra.Command, done string, change func(config.Config) (config.Config, error)) error {
	c, err := change(appConfig)
	if err != nil {
		return err
	}
	if err := config.SaveProfiles(c); err != nil {
		return fmt.Errorf("save the profiles: %w", err)
	}
	appConfig.Profiles, appConfig.DefaultProfile = c.Profiles, c.DefaultProfile
	_, err = fmt.Fprintln(cmd.OutOrStdout(), done)
	return err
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
	_, _ = fmt.Fprintln(w, "NAME\tLABEL\tTYPE\tDEFAULT\tSELECTED")
	for _, name := range names {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", name, appConfig.Profiles[name].Label, entryOf(name, appConfig.Profiles[name]).Type,
			mark(name == appConfig.DefaultProfile), mark(name == activeProfile))
	}
	return w.Flush()
}

// errProfileAmbiguous is the error for several profiles and none selected.
func errProfileAmbiguous() error {
	return fmt.Errorf("several profiles and none selected: pass --profile or set default_profile (profiles: %s)",
		strings.Join(appConfig.ProfileNames(), ", "))
}
