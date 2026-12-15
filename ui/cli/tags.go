// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
)

// tagCmd is the root command for tags.
var tagCmd = &cobra.Command{
	Use:   "tag",
	Short: "Manage tags of keys and accounts (list, show, rename, set)",
	Long: `Keys and accounts carry free-form tags such as "mine", "nitrokey",
"os:debian" or "site:berlin". Tags are lowercase letters, digits and . _ : / -
and need not be created: a tag exists while a key, an account or a rule uses it.
A tag can carry a color and a description; both are optional.

Tag keys with 'key tag', accounts with 'account tag', and give tagged keys to
tagged accounts with 'rule add'.`,
}

// tagListCmd lists all tags.
var tagListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all tags with their color, description and use",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			return listTags(cmd.Context(), c, cmd.OutOrStdout())
		})
	},
}

// tagShowCmd shows one tag.
var tagShowCmd = &cobra.Command{
	Use:   "show <tag>",
	Short: "Show a tag with its keys, accounts and rules",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			return showTag(cmd.Context(), c, cmd.OutOrStdout(), args[0])
		})
	},
}

// tagRenameCmd renames a tag everywhere.
var tagRenameCmd = &cobra.Command{
	Use:   "rename <old> <new>",
	Short: "Rename a tag on all keys, accounts and rules",
	Long: `Renames a tag on all keys, accounts and rules at once. If the new tag is
already in use, the two merge; the new tag's color and description win.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			if err := c.RenameTag(cmd.Context(), args[0], args[1]); err != nil {
				return fmt.Errorf("failed to rename tag: %w", err)
			}
			// RenameTag accepted both, so they normalize
			from, _ := client.NormalizeTag(args[0])
			to, _ := client.NormalizeTag(args[1])
			if from == to {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "Tag %s unchanged\n", to)
				return err
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Tag %s renamed to %s\n", from, to)
			return err
		})
	},
}

// tagSetCmd sets the color and description of a tag.
var tagSetCmd = &cobra.Command{
	Use:   "set <tag>",
	Short: "Set the color or description of a tag",
	Long: `Sets the color and/or description of a tag; a flag that is not given keeps
its value. --color takes one of gray, red, orange, yellow, green, cyan, blue,
magenta, a hex color (#rgb or #rrggbb) or "auto" for the color calculated from
the name. An empty --description removes it.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var color, description *string
		if cmd.Flags().Changed("color") {
			v, _ := cmd.Flags().GetString("color")
			color = &v
		}
		if cmd.Flags().Changed("description") {
			v, _ := cmd.Flags().GetString("description")
			description = &v
		}
		if color == nil && description == nil {
			return fmt.Errorf("give --color and/or --description")
		}
		return withClient(cmd, func(c client.Client) error {
			return setTag(cmd.Context(), c, cmd.OutOrStdout(), args[0], color, description)
		})
	},
}

// ruleCmd is the root command for rules.
var ruleCmd = &cobra.Command{
	Use:   "rule",
	Short: "Give keys to accounts by tag (list, add, set-expiry, delete)",
	Long: `A rule gives keys to accounts: a key (--key), all keys with a tag
(--key-tag) or every key (--all-keys) to an account (--account), all accounts
with a tag (--account-tag) or every account (--all-accounts). Rules are worked out on every deploy and
audit, so a key or host tagged later is covered too and shows up as pending.`,
}

// ruleListCmd lists the rules.
var ruleListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the rules",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		expired, _ := cmd.Flags().GetBool("expired")
		return withClient(cmd, func(c client.Client) error {
			return listRules(cmd.Context(), c, cmd.OutOrStdout(), expired)
		})
	},
}

// ruleAddCmd adds a rule.
var ruleAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Add a rule",
	Long: `Adds a rule. Give exactly one of --key, --key-tag and --all-keys, and
exactly one of --account, --account-tag and --all-accounts; all keys for all
accounts is refused.

Examples:
  keymaster rule add --key 7 --account root@web1
  keymaster rule add --key 7 --account-tag os:debian
  keymaster rule add --key-tag mine --account root@web1
  keymaster rule add --all-keys --account-tag lab
  keymaster rule add --key-tag admins --all-accounts --expires 2027-01-31`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		flags := cmd.Flags()
		keyTag, _ := flags.GetString("key-tag")
		accountName, _ := flags.GetString("account")
		accountTag, _ := flags.GetString("account-tag")
		allKeys, _ := flags.GetBool("all-keys")
		all, _ := flags.GetBool("all-accounts")
		expires, _ := flags.GetString("expires")
		var rule client.Rule
		if flags.Changed("key") {
			key, _ := flags.GetString("key")
			id, err := parseKeyID(key)
			if err != nil {
				return err
			}
			rule.PublicKeyId = id
		}
		rule.PublicKeyTag = keyTag
		if count(flags.Changed("key"), keyTag != "", allKeys) != 1 {
			return fmt.Errorf("give exactly one of --key, --key-tag and --all-keys")
		}
		if count(accountName != "", accountTag != "", all) != 1 {
			return fmt.Errorf("give exactly one of --account, --account-tag and --all-accounts")
		}
		rule.AccountTag = accountTag
		if expires != "" {
			t, err := parseDate(expires)
			if err != nil {
				return err
			}
			rule.ExpiresAt = t
		}
		return withClient(cmd, func(c client.Client) error {
			if accountName != "" {
				acc, err := findAccount(cmd.Context(), c, accountName)
				if err != nil {
					return err
				}
				rule.AccountId = acc.Id
			}
			created, err := c.CreateRule(cmd.Context(), rule)
			if err != nil {
				return fmt.Errorf("failed to add rule: %w", err)
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Rule added with ID: %d\n", created.Id); err != nil {
				return err
			}
			return warnUnmatchedRule(cmd.Context(), c, cmd.ErrOrStderr(), created)
		})
	},
}

// ruleSetExpiryCmd sets or clears the expiry of a rule.
var ruleSetExpiryCmd = &cobra.Command{
	Use:   "set-expiry <id> <date>",
	Short: "Set or clear the expiry of a rule",
	Long:  `Sets the expiry of a rule (YYYY-MM-DD) or clears it with 'never'.`,
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseRuleID(args[0])
		if err != nil {
			return err
		}
		var expiresAt time.Time
		if !strings.EqualFold(args[1], "never") {
			if expiresAt, err = parseDate(args[1]); err != nil {
				return err
			}
		}
		return withClient(cmd, func(c client.Client) error {
			if _, err := c.UpdateRule(cmd.Context(), id, expiresAt); err != nil {
				return fmt.Errorf("failed to set expiry: %w", err)
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Rule %d expires: %s\n", id, formatExpiry(expiresAt, "2006-01-02"))
			return err
		})
	},
}

// ruleDeleteCmd deletes a rule.
var ruleDeleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Delete a rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseRuleID(args[0])
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			if err := c.DeleteRule(cmd.Context(), id); err != nil {
				return fmt.Errorf("failed to delete rule: %w", err)
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Rule %d deleted\n", id)
			return err
		})
	},
}

// keyTagCmd adds tags to a key.
var keyTagCmd = &cobra.Command{
	Use:   "tag <id> <tag>...",
	Short: "Add tags to a key",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return editKeyTags(cmd, args, true)
	},
}

// keyUntagCmd removes tags from a key.
var keyUntagCmd = &cobra.Command{
	Use:   "untag <id> <tag>...",
	Short: "Remove tags from a key",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return editKeyTags(cmd, args, false)
	},
}

// accountTagCmd adds tags to an account.
var accountTagCmd = &cobra.Command{
	Use:   "tag <account> <tag>...",
	Short: "Add tags to an account",
	Long:  `Adds tags to an account, given by id, host, user@host or user@host:port.`,
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return editAccountTags(cmd, args, true)
	},
}

// accountUntagCmd removes tags from an account.
var accountUntagCmd = &cobra.Command{
	Use:   "untag <account> <tag>...",
	Short: "Remove tags from an account",
	Long:  `Removes tags from an account, given by id, host, user@host or user@host:port.`,
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return editAccountTags(cmd, args, false)
	},
}

func parseRuleID(s string) (client.RuleId, error) {
	id, err := parseKeyID(s)
	if err != nil {
		return 0, fmt.Errorf("invalid rule ID: %q", s)
	}
	return client.RuleId(id), nil
}

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date format (use YYYY-MM-DD): %w", err)
	}
	return t, nil
}

// formatTags renders tags for a table cell.
func formatTags(tags []string) string {
	return strings.Join(tags, ",")
}

// tagFlag reads the repeatable --tag flag of cmd, normalized.
func tagFlag(cmd *cobra.Command) ([]string, error) {
	tags, _ := cmd.Flags().GetStringArray("tag")
	return client.NormalizeTags(tags)
}

// withTags returns tags with change added or removed, sorted.
func withTags(tags, change []string, add bool) ([]string, error) {
	change, err := client.NormalizeTags(change)
	if err != nil {
		return nil, err
	}
	if add {
		return client.NormalizeTags(append(slices.Clone(tags), change...))
	}
	return slices.DeleteFunc(slices.Clone(tags), func(t string) bool { return slices.Contains(change, t) }), nil
}

func editKeyTags(cmd *cobra.Command, args []string, add bool) error {
	id, err := parseKeyID(args[0])
	if err != nil {
		return err
	}
	return withClient(cmd, func(c client.Client) error {
		var tags []string
		err := c.WithTransaction(cmd.Context(), func(ctx context.Context, c client.Client) error {
			key, err := c.GetPublicKey(ctx, id)
			if err != nil {
				return err
			}
			if tags, err = withTags(key.Tags, args[1:], add); err != nil {
				return err
			}
			return c.SetPublicKeyTags(ctx, id, tags)
		})
		if err != nil {
			return fmt.Errorf("failed to change tags: %w", err)
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "Key %d tags: %s\n", id, formatTags(tags))
		return err
	})
}

func editAccountTags(cmd *cobra.Command, args []string, add bool) error {
	return withClient(cmd, func(c client.Client) error {
		acc, err := findAccount(cmd.Context(), c, args[0])
		if err != nil {
			return err
		}
		var tags []string
		err = c.WithTransaction(cmd.Context(), func(ctx context.Context, c client.Client) error {
			acc, err := c.GetAccount(ctx, acc.Id)
			if err != nil {
				return err
			}
			if tags, err = withTags(acc.Tags, args[1:], add); err != nil {
				return err
			}
			return c.SetAccountTags(ctx, acc.Id, tags)
		})
		if err != nil {
			return fmt.Errorf("failed to change tags: %w", err)
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "Account %s tags: %s\n", acc, formatTags(tags))
		return err
	})
}

// warnUnmatchedRule warns on w when r gives no key to any active account
// yet, e.g. because of a typo in a tag; the rule stays, it may be meant for
// later.
func warnUnmatchedRule(ctx context.Context, c client.Client, w io.Writer, r client.Rule) error {
	keys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return err
	}
	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	key := slices.ContainsFunc(keys, func(k client.PublicKey) bool { return r.MatchesKey(k) && !client.Expired(k.ExpiresAt, now) })
	account := slices.ContainsFunc(accounts, func(a client.Account) bool { return a.IsActive && r.MatchesAccount(a.Id, a.Tags) })
	switch {
	case !key:
		_, err = fmt.Fprintln(w, "Warning: the rule matches no unexpired key yet.")
	case !account:
		_, err = fmt.Fprintln(w, "Warning: the rule matches no active account yet.")
	}
	return err
}

func listTags(ctx context.Context, c client.Client, out io.Writer) error {
	tags, err := c.ListTags(ctx)
	if err != nil {
		return fmt.Errorf("failed to list tags: %w", err)
	}
	if len(tags) == 0 {
		_, _ = fmt.Fprintln(out, "No tags found.")
		return nil
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "TAG\tKEYS\tACCOUNTS\tRULES\tCOLOR\tDESCRIPTION")
	for _, t := range tags {
		_, _ = fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%s\t%s\n", t.Name, t.PublicKeys, t.Accounts, t.Rules, client.TagColorText(t.Name, t.Color), oneLine(t.Description))
	}
	return w.Flush()
}

// oneLine keeps a table row on one line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// findTag returns the tag named name, normalized; a tag nobody uses is
// returned without counts.
func findTag(ctx context.Context, c client.Client, name string) (client.Tag, error) {
	name, err := client.NormalizeTag(name)
	if err != nil {
		return client.Tag{}, err
	}
	tags, err := c.ListTags(ctx)
	if err != nil {
		return client.Tag{}, err
	}
	if i := slices.IndexFunc(tags, func(t client.Tag) bool { return t.Name == name }); i >= 0 {
		return tags[i], nil
	}
	return client.Tag{Name: name}, nil
}

func showTag(ctx context.Context, c client.Client, out io.Writer, name string) error {
	tag, err := findTag(ctx, c, name)
	if err != nil {
		return err
	}
	if tag.PublicKeys+tag.Accounts+tag.Rules == 0 && tag.Color == "" && tag.Description == "" {
		return fmt.Errorf("unknown tag: %s", tag.Name)
	}
	_, _ = fmt.Fprintf(out, "Tag:          %s\n", tag.Name)
	_, _ = fmt.Fprintf(out, "Color:        %s\n", client.TagColorText(tag.Name, tag.Color))
	_, _ = fmt.Fprintf(out, "Description:  %s\n", tag.Description)

	keys, err := c.ListPublicKeys(ctx)
	if err != nil {
		return err
	}
	keys = slices.DeleteFunc(keys, func(k client.PublicKey) bool { return !slices.Contains(k.Tags, tag.Name) })
	_, _ = fmt.Fprintf(out, "\nKeys (%d):\n", len(keys))
	for _, k := range keys {
		_, _ = fmt.Fprintf(out, "  %d\t%s\t%s\n", k.Id, k.Comment, k.Description)
	}

	accounts, err := c.ListAccounts(ctx)
	if err != nil {
		return err
	}
	accounts = slices.DeleteFunc(accounts, func(a client.Account) bool { return !slices.Contains(a.Tags, tag.Name) })
	_, _ = fmt.Fprintf(out, "\nAccounts (%d):\n", len(accounts))
	for _, a := range accounts {
		_, _ = fmt.Fprintf(out, "  %d\t%s\t%s\n", a.Id, a, a.Description)
	}

	rules, err := c.ListRules(ctx, true)
	if err != nil {
		return err
	}
	rules = slices.DeleteFunc(rules, func(r client.Rule) bool { return r.PublicKeyTag != tag.Name && r.AccountTag != tag.Name })
	_, _ = fmt.Fprintf(out, "\nRules (%d):\n", len(rules))
	for _, r := range rules {
		_, _ = fmt.Fprintf(out, "  %d\t%s -> %s\t%s\n", r.Id, ruleKeys(r), ruleAccounts(r), formatExpiry(r.ExpiresAt, "2006-01-02"))
	}
	return nil
}

func setTag(ctx context.Context, c client.Client, out io.Writer, name string, color, description *string) error {
	tag, err := findTag(ctx, c, name)
	if err != nil {
		return err
	}
	if color != nil {
		tag.Color = *color
	}
	if description != nil {
		tag.Description = *description
	}
	if err := c.UpdateTag(ctx, tag.Name, tag.Color, tag.Description); err != nil {
		return fmt.Errorf("failed to set tag: %w", err)
	}
	_, err = fmt.Fprintf(out, "Tag %s updated\n", tag.Name)
	return err
}

// count is how many of set are true.
func count(set ...bool) int {
	n := 0
	for _, s := range set {
		if s {
			n++
		}
	}
	return n
}

// ruleKeys renders the key side of a rule.
func ruleKeys(r client.Rule) string {
	switch {
	case r.PublicKeyTag != "":
		return "tag " + r.PublicKeyTag
	case r.PublicKeyId != 0:
		return fmt.Sprintf("key %d", r.PublicKeyId)
	}
	return "all keys"
}

// ruleAccounts renders the account side of a rule.
func ruleAccounts(r client.Rule) string {
	switch {
	case r.AccountTag != "":
		return "tag " + r.AccountTag
	case r.AccountId != 0:
		return fmt.Sprintf("account %d", r.AccountId)
	}
	return "all accounts"
}

func listRules(ctx context.Context, c client.Client, out io.Writer, expired bool) error {
	rules, err := c.ListRules(ctx, expired)
	if err != nil {
		return fmt.Errorf("failed to list rules: %w", err)
	}
	if len(rules) == 0 {
		_, _ = fmt.Fprintln(out, "No rules found.")
		return nil
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ID\tKEYS\tACCOUNTS\tEXPIRES")
	for _, r := range rules {
		_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", r.Id, ruleKeys(r), ruleAccounts(r), formatExpiry(r.ExpiresAt, "2006-01-02"))
	}
	return w.Flush()
}

// registerTagCommands registers the tag and rule commands and the tag
// subcommands of key and account.
func registerTagCommands() {
	tagCmd.AddCommand(tagListCmd, tagShowCmd, tagRenameCmd, tagSetCmd)
	ruleCmd.AddCommand(ruleListCmd, ruleAddCmd, ruleSetExpiryCmd, ruleDeleteCmd)
	keyCmd.AddCommand(keyTagCmd, keyUntagCmd)
	accountCmd.AddCommand(accountTagCmd, accountUntagCmd)

	if tagSetCmd.Flags().Lookup("color") == nil {
		tagSetCmd.Flags().String("color", "", "Color: a name, #rgb, #rrggbb or auto")
		tagSetCmd.Flags().String("description", "", "Description; empty removes it")
	}
	if ruleListCmd.Flags().Lookup("expired") == nil {
		ruleListCmd.Flags().Bool("expired", false, "Include expired rules")
	}
	if ruleAddCmd.Flags().Lookup("key") == nil {
		ruleAddCmd.Flags().String("key", "", "Key ID")
		ruleAddCmd.Flags().String("key-tag", "", "All keys with this tag")
		ruleAddCmd.Flags().Bool("all-keys", false, "Every key")
		ruleAddCmd.Flags().String("account", "", "Account (id, host, user@host or user@host:port)")
		ruleAddCmd.Flags().String("account-tag", "", "All accounts with this tag")
		ruleAddCmd.Flags().Bool("all-accounts", false, "Every account")
		ruleAddCmd.Flags().String("expires", "", "Expiration date (YYYY-MM-DD)")
	}
}
