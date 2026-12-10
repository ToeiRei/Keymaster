// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"fmt"
	"io"
	"sort"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/urfave/cli/v3"
)

// accountsOperation is client.Client's DeployAccounts / VerifyAccounts.
type accountsOperation = func(ctx context.Context, requester client.UserRequester, progress chan<- client.ProgressAccounts, ids ...client.AccountId) error

// runAccountsOperation runs op on accounts, prints one result line per account
// and returns an error if the operation or any account failed. okVerb and
// failVerb phrase the per-account result, e.g. "deployed" / "deploy failed".
func runAccountsOperation(ctx context.Context, in io.Reader, out io.Writer, op accountsOperation, accounts []client.Account, okVerb, failVerb string) error {
	if len(accounts) == 0 {
		_, _ = fmt.Fprintln(out, "No accounts to process.")
		return nil
	}
	ids := make([]client.AccountId, len(accounts))
	for i, acc := range accounts {
		ids[i] = acc.Id
	}

	progress := make(chan client.ProgressAccounts)
	collected := make(chan client.ProgressAccounts, 1)
	go func() {
		var last client.ProgressAccounts
		for p := range progress {
			last = p
		}
		collected <- last
	}()
	opErr := op(ctx, newTerminalRequester(in, out), progress, ids...)
	close(progress)
	last := <-collected
	if opErr != nil {
		return opErr
	}

	sort.Slice(accounts, func(i, j int) bool { return accounts[i].Id < accounts[j].Id })
	failed := 0
	for _, acc := range accounts {
		p := last.Accounts[acc.Id]
		if p != nil && p.Err != nil {
			failed++
			_, _ = fmt.Fprintf(out, "%s: %s: %v\n", acc, failVerb, p.Err)
			continue
		}
		_, _ = fmt.Fprintf(out, "%s: %s\n", acc, okVerb)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d accounts failed", failed, len(accounts))
	}
	return nil
}

func (a *app) deployCmd() *cli.Command {
	return &cli.Command{
		Name:      "deploy",
		ArgsUsage: "[user@host]",
		Usage:     "Deploy authorized_keys to one or all hosts",
		Description: `Renders the authorized_keys file from the database state and deploys it.
If an account (id, host or user@host) is specified, deploys only to that account.
If no account is specified, deploys to all active accounts that have pending changes.`,
		ArgValidator: argsRange(0, 1),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return a.withClient(ctx, func(c client.Client) error {
				accounts, err := selectAccounts(ctx, c, cmd.Args().Slice(), c.ListAccountsDirty)
				if err != nil {
					return err
				}
				return runAccountsOperation(ctx, stdin(cmd), stdout(cmd), c.DeployAccounts, accounts, "deployed", "deploy failed")
			})
		},
	}
}

func (a *app) auditCmd() *cli.Command {
	return &cli.Command{
		Name:      "audit",
		ArgsUsage: "[user@host]",
		Usage:     "Audit hosts for configuration drift",
		Description: `Connects to the active hosts and verifies that their deployed authorized_keys
content matches the configuration stored in the database, detecting any drift.
If an account (id, host or user@host) is specified, only that account is audited.`,
		ArgValidator: argsRange(0, 1),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return a.withClient(ctx, func(c client.Client) error {
				accounts, err := selectAccounts(ctx, c, cmd.Args().Slice(), activeAccounts(c))
				if err != nil {
					return err
				}
				return runAccountsOperation(ctx, stdin(cmd), stdout(cmd), c.VerifyAccounts, accounts, "in sync", "drift detected")
			})
		},
	}
}

// forceYesFlags are the flags of commands that delete an account.
func forceYesFlags() []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "Delete the account even if Keymaster cannot be removed from the host"},
		&cli.BoolFlag{Name: "yes", Aliases: []string{"y"}, Usage: "Skip confirmation prompt"},
	}
}

func (a *app) decommissionCmd() *cli.Command {
	return &cli.Command{
		Name:      "decommission",
		ArgsUsage: "<account>",
		Usage:     "Remove Keymaster from a host and delete its account",
		Description: `Removes Keymaster's SSH access from the host (its key and header in
authorized_keys; other keys stay) and then deletes the account. The account is an id, host or user@host.
This is the same as 'account delete'.

If the host cannot be cleaned up the account is kept; use --force to delete it
anyway. Use --yes to skip the prompt.`,
		ArgValidator: exactArgs(1),
		Flags:        forceYesFlags(),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return a.withClient(ctx, func(c client.Client) error {
				acc, err := findAccount(ctx, c, cmd.Args().First())
				if err != nil {
					return err
				}
				return deleteAccountFromHost(ctx, c, stdin(cmd), stdout(cmd), acc.Id, cmd.Bool("force"), cmd.Bool("yes"))
			})
		},
	}
}

func activeAccounts(c client.Client) func(context.Context) ([]client.Account, error) {
	return func(ctx context.Context) ([]client.Account, error) {
		all, err := c.ListAccounts(ctx)
		if err != nil {
			return nil, err
		}
		var active []client.Account
		for _, acc := range all {
			if acc.IsActive {
				active = append(active, acc)
			}
		}
		return active, nil
	}
}

// selectAccounts returns the account named by args[0], or all accounts from
// fallback when no argument is given.
func selectAccounts(ctx context.Context, c client.Client, args []string, fallback func(context.Context) ([]client.Account, error)) ([]client.Account, error) {
	if len(args) > 0 {
		acc, err := findAccount(ctx, c, args[0])
		if err != nil {
			return nil, err
		}
		return []client.Account{acc}, nil
	}
	return fallback(ctx)
}
