// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/util/sshkey"
)

// showKeysCmd represents the 'show-keys' command.
var showKeysCmd = &cobra.Command{
	Use:   "show-keys <account>",
	Short: "Show which public keys an account would receive on deploy",
	Long: `Prints the active public keys (given by rules) that a deploy would write for
the account, in authorized_keys format. The account is an id, host, user@host or user@host:port.
Connector-specific content such as the Keymaster header is not included.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			acc, err := findAccount(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return showAccountKeys(cmd.Context(), c, cmd.OutOrStdout(), acc.Id)
		})
	},
}

// showAccountKeys prints the account's non-expired keys, one per line.
func showAccountKeys(ctx context.Context, c client.Client, out io.Writer, id client.AccountId) error {
	keys, err := c.ListAccountKeys(ctx, id, false)
	if err != nil {
		return err
	}
	for _, k := range keys {
		_, _ = fmt.Fprintf(out, "%s %s %s\n", k.Algorithm, k.Data, k.Comment)
	}
	return nil
}

// importCmd represents the 'import' command.
var importCmd = &cobra.Command{
	Use:   "import <authorized_keys_file>",
	Short: "Import public keys from an authorized_keys file",
	Long: `Reads a standard authorized_keys file and imports its public keys. Lines without
a comment, invalid lines and keys already present by algorithm and data are skipped.
Use '-' to read from stdin.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		r := cmd.InOrStdin()
		if args[0] != "-" {
			f, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			r = f
		}
		return withClient(cmd, func(c client.Client) error {
			return importAuthorizedKeys(cmd.Context(), c, r, cmd.OutOrStdout())
		})
	},
}

// importAuthorizedKeys imports every usable line of an authorized_keys stream.
func importAuthorizedKeys(ctx context.Context, c client.Client, r io.Reader, out io.Writer) error {
	imported, skipped := 0, 0
	existing, err := c.ListPublicKeys(ctx)
	if err != nil {
		return fmt.Errorf("failed to list existing keys: %w", err)
	}
	type identity struct{ algorithm, data string }
	seen := make(map[identity]bool, len(existing))
	for _, key := range existing {
		seen[identity{key.Algorithm, key.Data}] = true
	}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		alg, data, comment, warning, err := sshkey.Parse(line)
		if err != nil {
			skipped++
			_, _ = fmt.Fprintln(out, "Skipping invalid key line")
			continue
		}
		if comment == "" {
			skipped++
			_, _ = fmt.Fprintln(out, "Skipping key with empty comment")
			continue
		}
		id := identity{alg, data}
		if seen[id] {
			skipped++
			_, _ = fmt.Fprintf(out, "Skipping %s: key already exists\n", comment)
			continue
		}
		if _, err := c.CreatePublicKey(ctx, alg+" "+data, comment, "", time.Time{}); err != nil {
			skipped++
			_, _ = fmt.Fprintf(out, "Skipping %s: %v\n", comment, err)
			continue
		}
		seen[id] = true
		imported++
		_, _ = fmt.Fprintf(out, "Imported key: %s\n", comment)
		if warning != nil {
			_, _ = fmt.Fprintf(out, "Warning: %s: %v\n", comment, warning)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Import complete. Imported %d keys, skipped %d.\n", imported, skipped)
	return nil
}

// exportSSHConfigCmd represents the 'export-ssh-client-config' command.
var exportSSHConfigCmd = &cobra.Command{
	Use:   "export-ssh-client-config [output-file]",
	Short: "Export SSH config from active accounts",
	Long: `Generates an SSH config file with a Host entry for every active account.
The alias is user-host with dots replaced by dashes. Prints to stdout when no
output file is given.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			accounts, err := activeAccounts(c)(cmd.Context())
			if err != nil {
				return err
			}
			if len(accounts) == 0 {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No active accounts to export.")
				return nil
			}
			config := renderSSHConfig(accounts, time.Now())
			if len(args) == 0 {
				_, err = fmt.Fprint(cmd.OutOrStdout(), config)
				return err
			}
			if err := os.WriteFile(args[0], []byte(config), 0o644); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "SSH config written to %s\n", args[0])
			return nil
		})
	},
}

// renderSSHConfig builds an ssh_config with one Host block per account.
func renderSSHConfig(accounts []client.Account, now time.Time) string {
	var b strings.Builder
	b.WriteString("# SSH config generated by Keymaster\n")
	fmt.Fprintf(&b, "# date: %s\n\n", now.Format("2006-01-02 15:04:05"))
	aliases := map[string]int{}
	alias := func(acc client.Account) string {
		return fmt.Sprintf("%s-%s", acc.Username, strings.ReplaceAll(acc.Host, ".", "-"))
	}
	for _, acc := range accounts {
		aliases[alias(acc)]++
	}
	for _, acc := range accounts {
		alias := alias(acc)
		// a user on several ports of one host: the others get theirs
		if aliases[alias] > 1 && acc.Port != 0 && acc.Port != 22 {
			alias += fmt.Sprintf("-%d", acc.Port)
		}
		if acc.Description != "" {
			fmt.Fprintf(&b, "# %s\n", acc.Description)
		}
		fmt.Fprintf(&b, "Host %s\n    HostName %s\n    User %s\n", alias, acc.Host, acc.Username)
		if acc.Port != 0 && acc.Port != 22 {
			fmt.Fprintf(&b, "    Port %d\n", acc.Port)
		}
		b.WriteString("\n")
	}
	return b.String()
}
