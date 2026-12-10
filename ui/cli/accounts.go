// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"strconv"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/urfave/cli/v3"
)

func (a *app) accountCmd() *cli.Command {
	return &cli.Command{
		Name:  "account",
		Usage: "Manage SSH accounts (list, create, update, delete, assign keys)",
		Description: `The 'account' command group provides full account management capabilities:
  - List all accounts with status and assignment info
  - View detailed account information
  - Create new accounts
  - Update account properties (username, hostname, port, description, secret)
  - Enable/disable accounts (active/inactive status)
  - Delete accounts
  - Assign and unassign SSH keys to/from accounts`,
		Commands: []*cli.Command{
			a.accountListCmd(),
			a.accountShowCmd(),
			a.accountCreateCmd(),
			a.accountUpdateCmd(),
			a.accountActiveCmd("enable", "Enable an account (set to active)", "Enable an account by setting its status to active.", true),
			a.accountActiveCmd("disable", "Disable an account (set to inactive)", "Disable an account by setting its status to inactive. Bulk deploys skip inactive accounts.", false),
			a.accountDeleteCmd(),
			a.accountLinkCmd("assign-key", "Assign a public key to an account", `Assign a public key (by ID) to an account. The key will be deployed
to this account's authorized_keys file on next deploy.`, assignKey),
			a.accountLinkCmd("unassign-key", "Unassign a public key from an account", `Remove the assignment of a public key from an account.
The key will no longer be deployed to this account's authorized_keys.`, unassignKey),
		},
	}
}

func (a *app) accountListCmd() *cli.Command {
	return &cli.Command{
		Name:  "list",
		Usage: "List all accounts",
		Description: `Display all accounts in table format with their hostnames, descriptions and status.
You can filter by status (active, inactive) or search by hostname, username or description.`,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "status", Usage: "Filter by status (active or inactive)"},
			&cli.StringFlag{Name: "search", Usage: "Search by username, hostname, or description"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return a.withClient(ctx, func(c client.Client) error {
				return listAccounts(ctx, c, stdout(cmd), cmd.String("status"), cmd.String("search"))
			})
		},
	}
}

func (a *app) accountShowCmd() *cli.Command {
	return &cli.Command{
		Name:         "show",
		ArgsUsage:    "<id or hostname>",
		Usage:        "Show detailed account information",
		Description:  `Display full details of an account including assigned SSH keys.`,
		ArgValidator: exactArgs(1),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return a.withClient(ctx, func(c client.Client) error {
				return showAccount(ctx, c, stdout(cmd), cmd.Args().First())
			})
		},
	}
}

// secretFlags are the connector secret flags; verb prefixes their usage.
func secretFlags(verb string) []cli.Flag {
	return []cli.Flag{
		&cli.StringMapFlag{Name: "secret", Usage: verb + "connector secret field as key=value (repeatable)"},
		&cli.StringMapFlag{Name: "secret-file", Usage: verb + "connector secret field read from a file as key=path (repeatable)"},
	}
}

func (a *app) accountCreateCmd() *cli.Command {
	return &cli.Command{
		Name:  "create",
		Usage: "Create a new account",
		Description: `Create a new account with username, hostname, port and an optional description.
The connector's secret (for ssh: the private key) is passed with --secret key=value
or --secret-file key=path.`,
		ArgValidator: exactArgs(0),
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: "username", Aliases: []string{"u"}, Usage: "Username (required)"},
			&cli.StringFlag{Name: "hostname", Usage: "Hostname or IP (required)"},
			&cli.IntFlag{Name: "port", Value: 22, Usage: "Port"},
			&cli.StringFlag{Name: "description", Aliases: []string{"d"}, Usage: "What this host is"},
			&cli.StringFlag{Name: "connector", Value: "ssh", Usage: "Connector used to reach the host"},
		}, secretFlags("")...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			username, hostname := cmd.String("username"), cmd.String("hostname")
			if username == "" || hostname == "" {
				return fmt.Errorf("--username and --hostname are required")
			}
			secret, err := secretFromFlags(cmd)
			if err != nil {
				return err
			}
			return a.withClient(ctx, func(c client.Client) error {
				return createAccount(ctx, c, stdout(cmd), username, hostname, cmd.Int("port"), cmd.String("description"), cmd.String("connector"), secret)
			})
		},
	}
}

func (a *app) accountUpdateCmd() *cli.Command {
	return &cli.Command{
		Name:      "update",
		ArgsUsage: "<id>",
		Usage:     "Update account properties",
		Description: `Update username, hostname, port, description or connector secret of an existing account.
Fields that are not given stay as they are.`,
		ArgValidator: exactArgs(1),
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: "username", Aliases: []string{"u"}, Usage: "Update username"},
			&cli.StringFlag{Name: "hostname", Usage: "Update hostname"},
			&cli.IntFlag{Name: "port", Value: 22, Usage: "Update port"},
			&cli.StringFlag{Name: "description", Aliases: []string{"d"}, Usage: "Update description"},
		}, secretFlags("Update ")...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			id, err := parseAccountID(cmd.Args().First())
			if err != nil {
				return err
			}
			var changes accountChanges
			if cmd.IsSet("username") {
				changes.Username = new(cmd.String("username"))
			}
			if cmd.IsSet("hostname") {
				changes.Host = new(cmd.String("hostname"))
			}
			if cmd.IsSet("port") {
				changes.Port = new(cmd.Int("port"))
			}
			if cmd.IsSet("description") {
				changes.Description = new(cmd.String("description"))
			}
			if changes.Secret, err = secretFromFlags(cmd); err != nil {
				return err
			}
			return a.withClient(ctx, func(c client.Client) error {
				return updateAccount(ctx, c, stdout(cmd), id, changes)
			})
		},
	}
}

// accountActiveCmd enables or disables an account.
func (a *app) accountActiveCmd(name, usage, description string, active bool) *cli.Command {
	return &cli.Command{
		Name:         name,
		ArgsUsage:    "<id>",
		Usage:        usage,
		Description:  description,
		ArgValidator: exactArgs(1),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			id, err := parseAccountID(cmd.Args().First())
			if err != nil {
				return err
			}
			return a.withClient(ctx, func(c client.Client) error {
				return setAccountActive(ctx, c, stdout(cmd), id, active)
			})
		},
	}
}

func (a *app) accountDeleteCmd() *cli.Command {
	return &cli.Command{
		Name:      "delete",
		ArgsUsage: "<id>",
		Usage:     "Delete an account and remove Keymaster from its host",
		Description: `Delete an account. Keymaster's key and header are removed from the host's
authorized_keys first (other keys stay), then the account and its key
assignments are deleted.

If the host cannot be cleaned up the account is kept; use --force to delete it
anyway (Keymaster's key then stays on the host). Use --yes to skip the prompt.`,
		ArgValidator: exactArgs(1),
		Flags:        forceYesFlags(),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			id, err := parseAccountID(cmd.Args().First())
			if err != nil {
				return err
			}
			return a.withClient(ctx, func(c client.Client) error {
				return deleteAccountFromHost(ctx, c, stdin(cmd), stdout(cmd), id, cmd.Bool("force"), cmd.Bool("yes"))
			})
		},
	}
}

// accountLinkCmd assigns or unassigns a key with link.
func (a *app) accountLinkCmd(name, usage, description string, link func(context.Context, client.Client, io.Writer, client.AccountId, client.PublicKeyId) error) *cli.Command {
	return &cli.Command{
		Name:         name,
		ArgsUsage:    "<account-id> <key-id>",
		Usage:        usage,
		Description:  description,
		ArgValidator: exactArgs(2),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			accountID, keyID, err := parseLinkIDs(cmd.Args().Slice())
			if err != nil {
				return err
			}
			return a.withClient(ctx, func(c client.Client) error {
				return link(ctx, c, stdout(cmd), accountID, keyID)
			})
		},
	}
}

func parseAccountID(s string) (client.AccountId, error) {
	id, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid account ID: %w", err)
	}
	return client.AccountId(id), nil
}

func parseLinkIDs(args []string) (client.AccountId, client.PublicKeyId, error) {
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
func secretFromFlags(cmd *cli.Command) (map[string]string, error) {
	secret := map[string]string{}
	maps.Copy(secret, cmd.StringMap("secret"))
	for k, path := range cmd.StringMap("secret-file") {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read secret file for %q: %w", k, err)
		}
		secret[k] = string(data)
	}
	return secret, nil
}
