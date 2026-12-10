// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/urfave/cli/v3"
)

func (a *app) keyCmd() *cli.Command {
	return &cli.Command{
		Name:  "key",
		Usage: "Manage SSH public keys (list, add, delete, set-expiry)",
		Description: `The 'key' command group provides full public key management capabilities:
  - List all public keys with status and metadata
  - View detailed key information
  - Add new public keys
  - Delete public keys
  - Set or clear key expiration dates
  - Enable/disable global deployment status`,
		Commands: []*cli.Command{
			a.keyListCmd(),
			a.keyIDCmd("show", "Show detailed key information", `Display full details of a public key including accounts it's assigned to.`, showKey),
			a.keyAddCmd(),
			a.keyDeleteCmd(),
			a.keySetExpiryCmd(),
			a.keyIDCmd("enable-global", "Enable global deployment for a key", `Mark a key as global, so it will be deployed to all active accounts automatically.`, keyGlobal(true)),
			a.keyIDCmd("disable-global", "Disable global deployment for a key", `Remove global status from a key, so it will only be deployed to explicitly assigned accounts.`, keyGlobal(false)),
		},
	}
}

func (a *app) keyListCmd() *cli.Command {
	return &cli.Command{
		Name:  "list",
		Usage: "List all public keys",
		Description: `Display all public keys in table format with their algorithms, comments, and status.
You can filter by global status or search by comment/algorithm.`,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "global", Usage: "Filter by global status (yes or no)"},
			&cli.StringFlag{Name: "search", Usage: "Search by comment or algorithm"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return a.withClient(ctx, func(c client.Client) error {
				return listKeys(ctx, c, stdout(cmd), cmd.String("global"), cmd.String("search"))
			})
		},
	}
}

// keyIDCmd runs fn on the key given by id.
func (a *app) keyIDCmd(name, usage, description string, fn func(context.Context, client.Client, io.Writer, client.PublicKeyId) error) *cli.Command {
	return &cli.Command{
		Name:         name,
		ArgsUsage:    "<id>",
		Usage:        usage,
		Description:  description,
		ArgValidator: exactArgs(1),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			id, err := parseKeyID(cmd.Args().First())
			if err != nil {
				return err
			}
			return a.withClient(ctx, func(c client.Client) error {
				return fn(ctx, c, stdout(cmd), id)
			})
		},
	}
}

func keyGlobal(global bool) func(context.Context, client.Client, io.Writer, client.PublicKeyId) error {
	return func(ctx context.Context, c client.Client, out io.Writer, id client.PublicKeyId) error {
		return setKeyGlobal(ctx, c, out, id, global)
	}
}

func (a *app) keyAddCmd() *cli.Command {
	return &cli.Command{
		Name:         "add",
		Usage:        "Add a new public key",
		Description:  `Add a new SSH public key with algorithm, key data, and comment.`,
		ArgValidator: exactArgs(0),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "algorithm", Aliases: []string{"a"}, Usage: "Key algorithm (e.g., ssh-ed25519, ssh-rsa)", Required: true},
			&cli.StringFlag{Name: "key-data", Aliases: []string{"k"}, Usage: "Base64-encoded key data", Required: true},
			&cli.StringFlag{Name: "comment", Aliases: []string{"c"}, Usage: "Key comment/identifier", Required: true},
			&cli.BoolFlag{Name: "global", Aliases: []string{"g"}, Usage: "Deploy to all accounts"},
			&cli.StringFlag{Name: "expires", Usage: "Expiration date (YYYY-MM-DD)"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			algorithm, keyData, comment := cmd.String("algorithm"), cmd.String("key-data"), cmd.String("comment")
			if algorithm == "" {
				return fmt.Errorf("--algorithm is required")
			}
			if keyData == "" {
				return fmt.Errorf("--key-data is required")
			}
			if comment == "" {
				return fmt.Errorf("--comment is required")
			}
			var expiresAt time.Time
			if expires := cmd.String("expires"); expires != "" {
				parsed, err := time.Parse("2006-01-02", expires)
				if err != nil {
					return fmt.Errorf("invalid expiry date format (use YYYY-MM-DD): %w", err)
				}
				expiresAt = parsed
			}
			return a.withClient(ctx, func(c client.Client) error {
				return addKey(ctx, c, stdout(cmd), algorithm, keyData, comment, cmd.Bool("global"), expiresAt)
			})
		},
	}
}

func (a *app) keyDeleteCmd() *cli.Command {
	return &cli.Command{
		Name:         "delete",
		ArgsUsage:    "<id>",
		Usage:        "Delete a public key",
		Description:  `Delete a public key and remove it from all account assignments.`,
		ArgValidator: exactArgs(1),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "Skip confirmation prompt"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			id, err := parseKeyID(cmd.Args().First())
			if err != nil {
				return err
			}
			return a.withClient(ctx, func(c client.Client) error {
				return deleteKey(ctx, c, stdin(cmd), stdout(cmd), id, cmd.Bool("force"))
			})
		},
	}
}

func (a *app) keySetExpiryCmd() *cli.Command {
	return &cli.Command{
		Name:      "set-expiry",
		ArgsUsage: "<id> <date>",
		Usage:     "Set or clear key expiration date",
		Description: `Set the expiration date for a key (format: YYYY-MM-DD) or use 'never' to clear expiration.
Keys past their expiration date will not be deployed.`,
		ArgValidator: exactArgs(2),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			id, err := parseKeyID(cmd.Args().Get(0))
			if err != nil {
				return err
			}
			var expiresAt time.Time
			if date := cmd.Args().Get(1); !strings.EqualFold(date, "never") {
				expiresAt, err = time.Parse("2006-01-02", date)
				if err != nil {
					return fmt.Errorf("invalid date format (use YYYY-MM-DD or 'never'): %w", err)
				}
			}
			return a.withClient(ctx, func(c client.Client) error {
				return setKeyExpiry(ctx, c, stdout(cmd), id, expiresAt)
			})
		},
	}
}

func parseKeyID(s string) (client.PublicKeyId, error) {
	id, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid key ID: %w", err)
	}
	return client.PublicKeyId(id), nil
}

func formatExpiry(t time.Time, layout string) string {
	if t.IsZero() {
		return "never"
	}
	return t.Format(layout)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// listKeys prints all keys, optionally filtered by global status
// ("yes"/"true" or anything else for non-global) and a comment/algorithm search.
func listKeys(ctx context.Context, c client.Client, out io.Writer, globalFilter, searchTerm string) error {
	keys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return fmt.Errorf("failed to list keys: %w", err)
	}

	search := strings.ToLower(searchTerm)
	wantGlobal := globalFilter == "yes" || globalFilter == "true"
	var shown []client.PublicKey
	for _, key := range keys {
		if globalFilter != "" && key.IsGlobal != wantGlobal {
			continue
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(key.Comment), search) &&
			!strings.Contains(strings.ToLower(key.Algorithm), search) {
			continue
		}
		shown = append(shown, key)
	}

	if len(shown) == 0 {
		_, _ = fmt.Fprintln(out, "No keys found.")
		return nil
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ID\tALGORITHM\tCOMMENT\tGLOBAL\tEXPIRES")
	for _, key := range shown {
		_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n",
			key.Id, key.Algorithm, key.Comment, yesNo(key.IsGlobal), formatExpiry(key.ExpiresAt, "2006-01-02"))
	}
	return w.Flush()
}

// showKey prints the details of one key and the accounts it is deployed to.
func showKey(ctx context.Context, c client.Client, out io.Writer, id client.PublicKeyId) error {
	key, err := c.GetPublicKey(ctx, id)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "ID:         %d\n", key.Id)
	_, _ = fmt.Fprintf(out, "Algorithm:  %s\n", key.Algorithm)
	_, _ = fmt.Fprintf(out, "Comment:    %s\n", key.Comment)
	_, _ = fmt.Fprintf(out, "Global:     %s\n", yesNo(key.IsGlobal))
	_, _ = fmt.Fprintf(out, "Expires:    %s\n", formatExpiry(key.ExpiresAt, "2006-01-02 15:04:05"))
	_, _ = fmt.Fprintf(out, "Key Data:   %s... (truncated)\n", truncateString(key.Data, 50))

	accounts, err := c.ListAccountsLinkedToPublicKey(ctx, id, false)
	if err != nil || len(accounts) == 0 {
		return nil
	}
	_, _ = fmt.Fprintln(out, "\nAssigned Accounts:")
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ACCOUNT_ID\tUSERNAME\tHOSTNAME\tDESCRIPTION")
	for _, acc := range accounts {
		_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", acc.Id, acc.Username, acc.Host, acc.Description)
	}
	return w.Flush()
}

// addKey stores a new public key.
func addKey(ctx context.Context, c client.Client, out io.Writer, algorithm, keyData, comment string, isGlobal bool, expiresAt time.Time) error {
	key, err := c.CreatePublicKey(ctx, algorithm+" "+keyData, comment, isGlobal, expiresAt)
	if err != nil {
		return fmt.Errorf("failed to add key: %w", err)
	}
	_, _ = fmt.Fprintf(out, "Key added successfully with ID: %d\n", key.Id)
	return nil
}

// deleteKey deletes a key and its account assignments after confirmation,
// which is skipped with force.
func deleteKey(ctx context.Context, c client.Client, in io.Reader, out io.Writer, id client.PublicKeyId, force bool) error {
	key, err := c.GetPublicKey(ctx, id)
	if err != nil {
		return err
	}

	if !force {
		_, _ = fmt.Fprintf(out, "Delete key: %s (ID: %d)? (yes/no): ", key.Comment, id)
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if !strings.EqualFold(strings.TrimSpace(answer), "yes") {
			_, _ = fmt.Fprintln(out, "Deletion cancelled.")
			return nil
		}
	}

	if err := c.DeletePublicKeys(ctx, id); err != nil {
		return fmt.Errorf("failed to delete key: %w", err)
	}
	_, _ = fmt.Fprintf(out, "Key deleted: %s\n", key.Comment)
	return nil
}

// setKeyExpiry sets the expiry of a key; a zero time clears it.
func setKeyExpiry(ctx context.Context, c client.Client, out io.Writer, id client.PublicKeyId, expiresAt time.Time) error {
	key, err := c.GetPublicKey(ctx, id)
	if err != nil {
		return err
	}
	if _, err := c.UpdatePublicKey(ctx, id, key.Comment, key.IsGlobal, expiresAt); err != nil {
		return fmt.Errorf("failed to set expiry: %w", err)
	}

	if expiresAt.IsZero() {
		_, _ = fmt.Fprintf(out, "Key %d expiration cleared (never expires)\n", id)
	} else {
		_, _ = fmt.Fprintf(out, "Key %d expiration set to: %s\n", id, expiresAt.Format("2006-01-02"))
	}
	return nil
}

// setKeyGlobal switches the global deployment status of a key. Setting the
// status a key already has is reported, not an error.
func setKeyGlobal(ctx context.Context, c client.Client, out io.Writer, id client.PublicKeyId, global bool) error {
	key, err := c.GetPublicKey(ctx, id)
	if err != nil {
		return err
	}

	if key.IsGlobal == global {
		if global {
			_, _ = fmt.Fprintf(out, "Key %d is already global\n", id)
		} else {
			_, _ = fmt.Fprintf(out, "Key %d is already non-global\n", id)
		}
		return nil
	}

	if _, err := c.UpdatePublicKey(ctx, id, key.Comment, global, key.ExpiresAt); err != nil {
		return fmt.Errorf("failed to change global status: %w", err)
	}
	if global {
		_, _ = fmt.Fprintf(out, "Key %d enabled for global deployment\n", id)
	} else {
		_, _ = fmt.Fprintf(out, "Key %d disabled from global deployment\n", id)
	}
	return nil
}

// truncateString truncates a string to maxLen characters, adding "..." if truncated.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
