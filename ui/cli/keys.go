// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/ruleset"
	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// keyCmd is the root command for public key management operations.
var keyCmd = &cobra.Command{
	Use:   "key",
	Short: "Manage SSH public keys (list, add, delete, set-expiry)",
	Long: `The 'key' command group provides full public key management capabilities:
  - List all public keys with status and metadata
  - View detailed key information
  - Add new public keys
  - Delete public keys
  - Set or clear key expiration dates
  - Tag keys (see also the 'tag' and 'rule' commands)`,
}

// keyListCmd lists all public keys with optional filtering.
var keyListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all public keys",
	Long: `Display all public keys in table format with their algorithms, comments, and status.
You can filter by whether a rule gives them to all accounts (--all-accounts yes or no)
or by tags (--tag, repeatable: keys with all of them), or search by comment,
description, or algorithm.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		allFilter, _ := cmd.Flags().GetString("all-accounts")
		if allFilter == "" {
			allFilter, _ = cmd.Flags().GetString("global")
		}
		searchTerm, _ := cmd.Flags().GetString("search")
		tags, err := tagFlag(cmd)
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return listKeys(cmd.Context(), c, cmd.OutOrStdout(), allFilter, searchTerm, tags...)
		})
	},
}

// keyShowCmd displays detailed information about a specific key.
var keyShowCmd = &cobra.Command{
	Use:   "show <id>",
	Short: "Show detailed key information",
	Long:  `Display full details of a public key including the accounts it reaches.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseKeyID(args[0])
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return showKey(cmd.Context(), c, cmd.OutOrStdout(), id)
		})
	},
}

// keyAddCmd adds a new public key.
var keyAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Add a new public key",
	Long:  `Add a new SSH public key with algorithm, key data, and comment.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		algorithm, _ := cmd.Flags().GetString("algorithm")
		keyData, _ := cmd.Flags().GetString("key-data")
		comment, _ := cmd.Flags().GetString("comment")
		description, _ := cmd.Flags().GetString("description")
		allAccounts, _ := cmd.Flags().GetBool("all-accounts")
		if global, _ := cmd.Flags().GetBool("global"); global {
			allAccounts = true
		}
		expiresStr, _ := cmd.Flags().GetString("expires")
		tags, err := tagFlag(cmd)
		if err != nil {
			return err
		}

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
		if expiresStr != "" {
			parsed, err := time.Parse("2006-01-02", expiresStr)
			if err != nil {
				return fmt.Errorf("invalid expiry date format (use YYYY-MM-DD): %w", err)
			}
			expiresAt = parsed
		}

		return withClient(cmd, func(c client.Client) error {
			return addKey(cmd.Context(), c, cmd.OutOrStdout(), algorithm, keyData, comment, description, allAccounts, expiresAt, tags...)
		})
	},
}

// keySetDescriptionCmd changes or clears the human-readable description.
var keySetDescriptionCmd = &cobra.Command{
	Use:   "set-description <id> <description>",
	Short: "Set or clear a key description",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseKeyID(args[0])
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return setKeyDescription(cmd.Context(), c, cmd.OutOrStdout(), id, args[1])
		})
	},
}

// keyDeleteCmd deletes a public key.
var keyDeleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Delete a public key",
	Long:  `Delete a public key and the rules naming it.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseKeyID(args[0])
		if err != nil {
			return err
		}
		force, _ := cmd.Flags().GetBool("force")
		return withClient(cmd, func(c client.Client) error {
			return deleteKey(cmd.Context(), c, cmd.InOrStdin(), cmd.OutOrStdout(), id, force)
		})
	},
}

// keySetExpiryCmd sets or clears the expiration date for a key.
var keySetExpiryCmd = &cobra.Command{
	Use:   "set-expiry <id> <date>",
	Short: "Set or clear key expiration date",
	Long: `Set the expiration date for a key (format: YYYY-MM-DD) or use 'never' to clear expiration.
Keys past their expiration date will not be deployed.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseKeyID(args[0])
		if err != nil {
			return err
		}
		var expiresAt time.Time
		if !strings.EqualFold(args[1], "never") {
			expiresAt, err = time.Parse("2006-01-02", args[1])
			if err != nil {
				return fmt.Errorf("invalid date format (use YYYY-MM-DD or 'never'): %w", err)
			}
		}
		return withClient(cmd, func(c client.Client) error {
			return setKeyExpiry(cmd.Context(), c, cmd.OutOrStdout(), id, expiresAt)
		})
	},
}

// keyEnableGlobalCmd gives a key to all accounts.
var keyEnableGlobalCmd = &cobra.Command{
	Use:   "enable-global <id>",
	Short: "Give a key to all accounts",
	Long: `Give a key to all accounts with a rule, so it is deployed to all active accounts
automatically.`,
	Deprecated: "use 'rule add --key <id> --all-accounts' instead",
	Args:       cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseKeyID(args[0])
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return setKeyGlobal(cmd.Context(), c, cmd.OutOrStdout(), id, true)
		})
	},
}

// keyDisableGlobalCmd deletes the rule giving a key to all accounts.
var keyDisableGlobalCmd = &cobra.Command{
	Use:   "disable-global <id>",
	Short: "Stop giving a key to all accounts",
	Long: `Remove the rule giving a key to all accounts, so it is only deployed where
other rules put it.`,
	Deprecated: "use 'rule delete <id>' instead (see 'rule list')",
	Args:       cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseKeyID(args[0])
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			return setKeyGlobal(cmd.Context(), c, cmd.OutOrStdout(), id, false)
		})
	},
}

func parseKeyID(s string) (client.PublicKeyId, error) {
	id, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid key ID: %w", err)
	}
	if id <= 0 {
		return 0, fmt.Errorf("invalid key ID: %d", id)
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

// listKeys prints all keys, optionally filtered by whether a rule gives
// them to all accounts ("yes"/"true", anything else for no), a metadata
// search and tags (keys with all of them).
func listKeys(ctx context.Context, c client.Client, out io.Writer, allFilter, searchTerm string, tags ...string) error {
	keys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return fmt.Errorf("failed to list keys: %w", err)
	}
	rules, err := c.ListRules(ctx, false)
	if err != nil {
		return fmt.Errorf("failed to list keys: %w", err)
	}
	now := time.Now()
	all := func(k client.PublicKey) bool { return ruleset.AllAccounts(rules, k, now) }

	search := strings.ToLower(searchTerm)
	wantAll := allFilter == "yes" || allFilter == "true"
	var shown []client.PublicKey
	for _, key := range keys {
		if allFilter != "" && all(key) != wantAll {
			continue
		}
		if !client.HasTags(key.Tags, tags) {
			continue
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(key.Comment), search) &&
			!strings.Contains(strings.ToLower(key.Description), search) &&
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
	_, _ = fmt.Fprintln(w, "ID\tALGORITHM\tCOMMENT\tDESCRIPTION\tALL_ACCOUNTS\tEXPIRES\tTAGS")
	for _, key := range shown {
		_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
			key.Id, key.Algorithm, key.Comment, key.Description, yesNo(all(key)), formatExpiry(key.ExpiresAt, "2006-01-02"), formatTags(key.Tags))
	}
	return w.Flush()
}

// showKey prints the details of one key and the accounts it is deployed to.
func showKey(ctx context.Context, c client.Client, out io.Writer, id client.PublicKeyId) error {
	key, err := c.GetPublicKey(ctx, id)
	if err != nil {
		return err
	}

	rules, err := c.ListRules(ctx, false)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "ID:            %d\n", key.Id)
	_, _ = fmt.Fprintf(out, "Algorithm:     %s\n", key.Algorithm)
	_, _ = fmt.Fprintf(out, "Comment:       %s\n", key.Comment)
	_, _ = fmt.Fprintf(out, "Description:   %s\n", key.Description)
	_, _ = fmt.Fprintf(out, "All accounts:  %s\n", yesNo(ruleset.AllAccounts(rules, key, time.Now())))
	_, _ = fmt.Fprintf(out, "Expires:       %s\n", formatExpiry(key.ExpiresAt, "2006-01-02 15:04:05"))
	_, _ = fmt.Fprintf(out, "Key Data:      %s... (truncated)\n", truncateString(key.Data, 50))
	_, _ = fmt.Fprintf(out, "Tags:          %s\n", formatTags(key.Tags))

	accounts, err := c.ListKeyAccounts(ctx, id, false)
	if err != nil || len(accounts) == 0 {
		return nil
	}
	_, _ = fmt.Fprintln(out, "\nAccounts:")
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ACCOUNT_ID\tUSERNAME\tHOSTNAME\tDESCRIPTION")
	for _, acc := range accounts {
		_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", acc.Id, acc.Username, acc.Host, acc.Description)
	}
	return w.Flush()
}

// addKey stores a new public key with its tags, with allAccounts a rule
// giving it to all accounts; either all of it is stored or nothing.
func addKey(ctx context.Context, c client.Client, out io.Writer, algorithm, keyData, comment, description string, allAccounts bool, expiresAt time.Time, tags ...string) error {
	var key client.PublicKey
	err := c.WithTransaction(ctx, func(ctx context.Context, c client.Client) error {
		var err error
		if key, err = c.CreatePublicKey(ctx, algorithm+" "+keyData, comment, description, expiresAt); err != nil {
			return err
		}
		if len(tags) > 0 {
			if err := c.SetPublicKeyTags(ctx, key.Id, tags); err != nil {
				return err
			}
		}
		if allAccounts {
			_, err := c.CreateRule(ctx, client.Rule{PublicKeyId: key.Id})
			return err
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to add key: %w", err)
	}
	_, _ = fmt.Fprintf(out, "Key added successfully with ID: %d\n", key.Id)
	if _, _, _, warning, _ := sshkey.Parse(algorithm + " " + keyData); warning != nil {
		_, _ = fmt.Fprintf(out, "Warning: %v\n", warning)
	}
	return nil
}

// deleteKey deletes a key and the rules naming it after confirmation,
// which is skipped with force.
func deleteKey(ctx context.Context, c client.Client, in io.Reader, out io.Writer, id client.PublicKeyId, force bool) error {
	key, err := c.GetPublicKey(ctx, id)
	if err != nil {
		return err
	}

	if !force {
		_, _ = fmt.Fprintf(out, "Delete key: %s (ID: %d)? (yes/no): ", key.Comment, id)
		if !strings.EqualFold(newTerminalRequester(ctx, in, out).readLine(), "yes") {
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
	if _, err := c.UpdatePublicKey(ctx, id, key.Comment, key.Description, expiresAt); err != nil {
		return fmt.Errorf("failed to set expiry: %w", err)
	}

	if expiresAt.IsZero() {
		_, _ = fmt.Fprintf(out, "Key %d expiration cleared (never expires)\n", id)
	} else {
		_, _ = fmt.Fprintf(out, "Key %d expiration set to: %s\n", id, expiresAt.Format("2006-01-02"))
	}
	return nil
}

// setKeyGlobal gives a key to all accounts with a rule, or deletes that
// rule; a key that already is so is reported, not an error. Switching on
// lifts an expired rule.
func setKeyGlobal(ctx context.Context, c client.Client, out io.Writer, id client.PublicKeyId, on bool) error {
	if _, err := c.GetPublicKey(ctx, id); err != nil {
		return err
	}
	rules, err := c.ListRules(ctx, true)
	if err != nil {
		return err
	}
	r, ok := ruleset.Find(rules, client.Rule{PublicKeyId: id})
	switch {
	case on && !ok:
		if r, err = c.CreateRule(ctx, client.Rule{PublicKeyId: id}); err != nil {
			return fmt.Errorf("failed to give the key to all accounts: %w", err)
		}
	case on && client.Expired(r.ExpiresAt, time.Now()):
		if _, err := c.UpdateRule(ctx, r.Id, time.Time{}); err != nil {
			return fmt.Errorf("failed to give the key to all accounts: %w", err)
		}
	case on:
		_, _ = fmt.Fprintf(out, "Key %d already goes to all accounts (rule %d)\n", id, r.Id)
		return nil
	case !ok:
		_, _ = fmt.Fprintf(out, "No rule gives key %d to all accounts\n", id)
		return nil
	default:
		if err := c.DeleteRule(ctx, r.Id); err != nil {
			return fmt.Errorf("failed to delete rule %d: %w", r.Id, err)
		}
		_, _ = fmt.Fprintf(out, "Rule %d deleted: key %d no longer goes to all accounts\n", r.Id, id)
		return nil
	}
	_, _ = fmt.Fprintf(out, "Key %d goes to all accounts (rule %d)\n", id, r.Id)
	return nil
}

func setKeyDescription(ctx context.Context, c client.Client, out io.Writer, id client.PublicKeyId, description string) error {
	key, err := c.GetPublicKey(ctx, id)
	if err != nil {
		return err
	}
	if _, err := c.UpdatePublicKey(ctx, id, key.Comment, description, key.ExpiresAt); err != nil {
		return fmt.Errorf("failed to set description: %w", err)
	}
	_, err = fmt.Fprintf(out, "Key %d description updated\n", id)
	return err
}

// registerKeyCommands registers all key-related subcommands.
func registerKeyCommands() {
	keyCmd.AddCommand(keyListCmd)
	keyCmd.AddCommand(keyShowCmd)
	keyCmd.AddCommand(keyAddCmd)
	keyCmd.AddCommand(keyDeleteCmd)
	keyCmd.AddCommand(keySetExpiryCmd)
	keyCmd.AddCommand(keySetDescriptionCmd)
	keyCmd.AddCommand(keyEnableGlobalCmd)
	keyCmd.AddCommand(keyDisableGlobalCmd)

	// Setup flags for add (only if not already defined)
	if keyAddCmd.Flags().Lookup("algorithm") == nil {
		keyAddCmd.Flags().StringP("algorithm", "a", "", "Key algorithm (e.g., ssh-ed25519, ssh-rsa) (required)")
		keyAddCmd.Flags().StringP("key-data", "k", "", "Base64-encoded key data (required)")
		keyAddCmd.Flags().StringP("comment", "c", "", "Key comment/identifier (required)")
		keyAddCmd.Flags().String("description", "", "Optional description identifying the key")
		keyAddCmd.Flags().Bool("all-accounts", false, "Give the key to all accounts (adds a rule)")
		keyAddCmd.Flags().BoolP("global", "g", false, "Give the key to all accounts (adds a rule)")
		_ = keyAddCmd.Flags().MarkDeprecated("global", "use --all-accounts")
		keyAddCmd.Flags().StringArray("tag", nil, "Tag the key (repeatable)")
		keyAddCmd.Flags().String("expires", "", "Expiration date (YYYY-MM-DD)")
		_ = keyAddCmd.MarkFlagRequired("algorithm")
		_ = keyAddCmd.MarkFlagRequired("key-data")
		_ = keyAddCmd.MarkFlagRequired("comment")
	}

	// Setup flags for delete (only if not already defined)
	if keyDeleteCmd.Flags().Lookup("force") == nil {
		keyDeleteCmd.Flags().BoolP("force", "f", false, "Skip confirmation prompt")
	}

	// Setup flags for list (only if not already defined)
	if keyListCmd.Flags().Lookup("global") == nil {
		keyListCmd.Flags().String("all-accounts", "", "Only keys a rule gives to all accounts (yes) or not (no)")
		keyListCmd.Flags().String("global", "", "Only keys a rule gives to all accounts (yes) or not (no)")
		_ = keyListCmd.Flags().MarkDeprecated("global", "use --all-accounts")
		keyListCmd.Flags().String("search", "", "Search by comment, description, or algorithm")
		keyListCmd.Flags().StringArray("tag", nil, "Only keys with this tag (repeatable: all of them)")
	}
}

// truncateString truncates a string to maxLen characters, adding "..." if truncated.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
