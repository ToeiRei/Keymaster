// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"fmt"
	"maps"
	"os"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
)

// accountCmd is the root command for account management operations.
var accountCmd = &cobra.Command{
	Use:   "account",
	Short: "Manage SSH accounts (list, create, update, delete, tag)",
	Long: `The 'account' command group provides full account management capabilities:
  - List all accounts with status and tags
  - View detailed account information
  - Create new accounts
  - Update account properties (username, hostname, port, description, secret)
  - Enable/disable accounts (active/inactive status)
  - Delete accounts
  - Tag accounts (see also the 'tag' and 'rule' commands)`,
}

// accountListCmd lists all accounts with optional filtering.
var accountListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all accounts",
	Long: `Display all accounts in table format with their hostnames, descriptions and status.
You can filter by status (active, inactive) or tags (--tag, repeatable: accounts with
all of them), or search by hostname, username or description.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		statusFilter, _ := cmd.Flags().GetString("status")
		searchTerm, _ := cmd.Flags().GetString("search")
		tags, err := tagFlag(cmd)
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return listAccounts(cmd.Context(), c, cmd.OutOrStdout(), statusFilter, searchTerm, tags...)
		})
	},
}

// accountShowCmd displays detailed information about a specific account.
var accountShowCmd = &cobra.Command{
	Use:   "show <id or hostname>",
	Short: "Show detailed account information",
	Long: `Display full details of an account including the SSH keys that reach it and
the rules that give them.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			return showAccount(cmd.Context(), c, cmd.OutOrStdout(), args[0])
		})
	},
}

// accountServersCmd lists the server software the accounts' hosts run.
var accountServersCmd = &cobra.Command{
	Use:   "servers",
	Short: "List the SSH servers the hosts run",
	Long: `Group the accounts by the server software and version their hosts reported
at the last login, most accounts first. Accounts Keymaster has not logged in to
yet are listed last as "unknown". No host is contacted.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			return listServers(cmd.Context(), c, cmd.OutOrStdout())
		})
	},
}

// accountHealthCmd lists what to look at on the accounts' hosts.
var accountHealthCmd = &cobra.Command{
	Use:   "health",
	Short: "List hosts that need attention",
	Long: `List one line per finding, most serious first: hosts that keep failing or
were not reached for a long time, unfinished key rotations, weak key lines,
logins without Keymaster's key and servers supported on a best effort basis.
Inactive accounts are left out. No host is contacted.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			return listHealth(cmd.Context(), c, cmd.OutOrStdout())
		})
	},
}

// accountCreateCmd creates a new account.
var accountCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new account",
	Long: `Create a new account with username, hostname, port and an optional description.
The connector's secret (for ssh: the private key) is passed with --secret key=value
or --secret-file key=path.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		username, _ := cmd.Flags().GetString("username")
		hostname, _ := cmd.Flags().GetString("hostname")
		if username == "" || hostname == "" {
			return fmt.Errorf("--username and --hostname are required")
		}
		port, _ := cmd.Flags().GetInt("port")
		description, _ := cmd.Flags().GetString("description")
		connectorKey, _ := cmd.Flags().GetString("connector")
		secret, err := secretFromFlags(cmd)
		if err != nil {
			return err
		}
		tags, err := tagFlag(cmd)
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return createAccount(cmd.Context(), c, cmd.OutOrStdout(), username, hostname, port, description, connectorKey, secret, tags...)
		})
	},
}

// accountUpdateCmd updates account properties.
var accountUpdateCmd = &cobra.Command{
	Use:   "update <id>",
	Short: "Update account properties",
	Long: `Update username, hostname, port, description or connector secret of an existing account.
Fields that are not given stay as they are.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseAccountID(args[0])
		if err != nil {
			return err
		}
		var changes accountChanges
		flags := cmd.Flags()
		if flags.Changed("username") {
			v, _ := flags.GetString("username")
			changes.Username = &v
		}
		if flags.Changed("hostname") {
			v, _ := flags.GetString("hostname")
			changes.Host = &v
		}
		if flags.Changed("port") {
			v, _ := flags.GetInt("port")
			changes.Port = &v
		}
		if flags.Changed("description") {
			v, _ := flags.GetString("description")
			changes.Description = &v
		}
		if changes.Secret, err = secretFromFlags(cmd); err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return updateAccount(cmd.Context(), c, cmd.OutOrStdout(), id, changes)
		})
	},
}

// accountEnableCmd enables an account (sets it to active).
var accountEnableCmd = &cobra.Command{
	Use:   "enable <id>",
	Short: "Enable an account (set to active)",
	Long:  `Enable an account by setting its status to active.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseAccountID(args[0])
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return setAccountActive(cmd.Context(), c, cmd.OutOrStdout(), id, true)
		})
	},
}

// accountDisableCmd disables an account (sets it to inactive).
var accountDisableCmd = &cobra.Command{
	Use:   "disable <id>",
	Short: "Disable an account (set to inactive)",
	Long:  `Disable an account by setting its status to inactive. Bulk deploys skip inactive accounts.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseAccountID(args[0])
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return setAccountActive(cmd.Context(), c, cmd.OutOrStdout(), id, false)
		})
	},
}

// accountDeleteCmd deletes an account and retreats from its host.
var accountDeleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Delete an account and remove Keymaster from its host",
	Long: `Delete an account. Keymaster's key and header are removed from the host's
authorized_keys first (other keys stay), then the account and the rules
naming it are deleted.

If the host cannot be cleaned up the account is kept; use --force to delete it
anyway (Keymaster's key then stays on the host). Use --yes to skip the prompt.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseAccountID(args[0])
		if err != nil {
			return err
		}
		force, _ := cmd.Flags().GetBool("force")
		yes, _ := cmd.Flags().GetBool("yes")
		return withClient(cmd, func(c client.Client) error {
			return deleteAccountFromHost(cmd.Context(), c, cmd.InOrStdin(), cmd.OutOrStdout(), id, force, yes)
		})
	},
}

// accountAssignKeyCmd assigns a key to an account.
var accountAssignKeyCmd = &cobra.Command{
	Use:        "assign-key <account-id> <key-id>",
	Short:      "Assign a public key to an account",
	Deprecated: "use 'rule add --key <key-id> --account <account-id>' instead",
	Long: `Assign a public key (by ID) to an account with a rule. The key will be
deployed to this account's authorized_keys file on next deploy.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		accountID, keyID, err := parseAccountKeyIDs(args)
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return assignKey(cmd.Context(), c, cmd.OutOrStdout(), accountID, keyID)
		})
	},
}

// accountUnassignKeyCmd unassigns a key from an account.
var accountUnassignKeyCmd = &cobra.Command{
	Use:        "unassign-key <account-id> <key-id>",
	Short:      "Unassign a public key from an account",
	Deprecated: "use 'rule delete' instead",
	Long: `Delete the rule that gives a public key to an account. Rules for tags
or all accounts stay. The key will no longer be deployed through that rule.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		accountID, keyID, err := parseAccountKeyIDs(args)
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return unassignKey(cmd.Context(), c, cmd.OutOrStdout(), accountID, keyID)
		})
	},
}

func parseAccountID(s string) (client.AccountId, error) {
	id, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid account ID: %w", err)
	}
	if id <= 0 {
		return 0, fmt.Errorf("invalid account ID: %d", id)
	}
	return client.AccountId(id), nil
}

func parseAccountKeyIDs(args []string) (client.AccountId, client.PublicKeyId, error) {
	accountID, err := parseAccountID(args[0])
	if err != nil {
		return 0, 0, err
	}
	keyID, err := parseKeyID(args[1])
	if err != nil {
		return 0, 0, err
	}
	return accountID, keyID, nil
}

// secretFromFlags merges --secret key=value and --secret-file key=path into
// one connector secret map.
func secretFromFlags(cmd *cobra.Command) (map[string]string, error) {
	secret := map[string]string{}
	values, _ := cmd.Flags().GetStringToString("secret")
	maps.Copy(secret, values)
	files, _ := cmd.Flags().GetStringToString("secret-file")
	for k, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read secret file for %q: %w", k, err)
		}
		secret[k] = string(data)
	}
	return secret, nil
}

// registerAccountCommands registers all account-related subcommands.
func registerAccountCommands() {
	accountCmd.AddCommand(accountListCmd)
	accountCmd.AddCommand(accountShowCmd)
	accountCmd.AddCommand(accountServersCmd)
	accountCmd.AddCommand(accountHealthCmd)
	accountCmd.AddCommand(accountCreateCmd)
	accountCmd.AddCommand(accountUpdateCmd)
	accountCmd.AddCommand(accountEnableCmd)
	accountCmd.AddCommand(accountDisableCmd)
	accountCmd.AddCommand(accountDeleteCmd)
	accountCmd.AddCommand(accountAssignKeyCmd)
	accountCmd.AddCommand(accountUnassignKeyCmd)

	// Setup flags for create (only if not already defined)
	if accountCreateCmd.Flags().Lookup("username") == nil {
		accountCreateCmd.Flags().StringP("username", "u", "", "Username (required)")
		accountCreateCmd.Flags().String("hostname", "", "Hostname or IP (required)")
		accountCreateCmd.Flags().Int("port", 22, "Port (1-65535)")
		accountCreateCmd.Flags().StringP("description", "d", "", "What this host is")
		accountCreateCmd.Flags().String("connector", "ssh", "Connector used to reach the host")
		accountCreateCmd.Flags().StringToString("secret", nil, "Connector secret field as key=value (repeatable)")
		accountCreateCmd.Flags().StringToString("secret-file", nil, "Connector secret field read from a file as key=path (repeatable)")
		accountCreateCmd.Flags().StringArray("tag", nil, "Tag the account (repeatable)")
	}

	// Setup flags for update (only if not already defined)
	if accountUpdateCmd.Flags().Lookup("hostname") == nil {
		accountUpdateCmd.Flags().StringP("username", "u", "", "Update username")
		accountUpdateCmd.Flags().String("hostname", "", "Update hostname")
		accountUpdateCmd.Flags().Int("port", 22, "Update port (1-65535)")
		accountUpdateCmd.Flags().StringP("description", "d", "", "Update description")
		accountUpdateCmd.Flags().StringToString("secret", nil, "Update connector secret field as key=value (repeatable)")
		accountUpdateCmd.Flags().StringToString("secret-file", nil, "Update connector secret field from a file as key=path (repeatable)")
	}

	// Setup flags for delete (only if not already defined)
	if accountDeleteCmd.Flags().Lookup("force") == nil {
		accountDeleteCmd.Flags().BoolP("force", "f", false, "Delete the account even if Keymaster cannot be removed from the host")
		accountDeleteCmd.Flags().BoolP("yes", "y", false, "Skip confirmation prompt")
	}

	// Setup flags for list (only if not already defined)
	if accountListCmd.Flags().Lookup("status") == nil {
		accountListCmd.Flags().String("status", "", "Filter by status (active or inactive)")
		accountListCmd.Flags().String("search", "", "Search by username, hostname, or description")
		accountListCmd.Flags().StringArray("tag", nil, "Only accounts with this tag (repeatable: all of them)")
	}
}
