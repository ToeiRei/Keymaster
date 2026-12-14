// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/config"
)

// printAccountProgress prints connector progress lines until progress is closed.
// The returned channel is closed once everything was printed.
func printAccountProgress(out io.Writer, progress <-chan client.ProgressAccount) <-chan struct{} {
	printed := make(chan struct{})
	go func() {
		defer close(printed)
		for p := range progress {
			if p.Status != nil {
				_, _ = fmt.Fprintf(out, "  %3.0f%% %s\n", p.Progress*100, p.Status)
			}
		}
	}()
	return printed
}

// rotateAccountKey rotates the Keymaster key of one account and reports the
// result. An empty keyType keeps the type of the current key.
func rotateAccountKey(ctx context.Context, c client.Client, in io.Reader, out io.Writer, account client.Account, keyType string) error {
	_, _ = fmt.Fprintf(out, "Rotating key for %s\n", account)
	progress := make(chan client.ProgressAccount)
	printed := printAccountProgress(out, progress)
	err := c.RotateAccountKey(ctx, newTerminalRequester(ctx, in, out), progress, account.Id, keyType)
	close(progress)
	<-printed
	if err != nil {
		return fmt.Errorf("could not rotate key for %s: %w", account, err)
	}
	_, _ = fmt.Fprintf(out, "%s: key rotated\n", account)
	return nil
}

// rotateKeyCmd represents the 'rotate-key' command.
var rotateKeyCmd = &cobra.Command{
	Use:   "rotate-key <account>",
	Short: "Rotate the key Keymaster uses to reach an account",
	Long: `Generates a new key pair for the account (id, host or user@host), installs it
on the host, verifies that it can log in and only then replaces the stored key.
If anything fails the host and the stored key stay as they were.

The new key has the same type as the old one. Use --type to change it:
  ed25519          the default for new accounts
  ecdsa-p384       for hosts that do not accept Ed25519
  ecdsa-p256       for older hosts that take neither Ed25519 nor P-384
  rsa              3072-bit RSA, for old or embedded SSH servers
  mldsa44-ed25519  post-quantum hybrid, needs OpenSSH 10.6 or later on the host

Use --all to rotate every active account; failures do not stop the others.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		all, _ := cmd.Flags().GetBool("all")
		keyType, _ := cmd.Flags().GetString("type")
		if all == (len(args) == 1) {
			return errors.New("specify exactly one of <account> or --all")
		}
		return withClient(cmd, func(c client.Client) error {
			accounts, err := selectAccounts(cmd.Context(), c, args, nil, activeAccounts(c))
			if err != nil {
				return err
			}
			failed := 0
			for _, account := range accounts {
				if err := rotateAccountKey(cmd.Context(), c, cmd.InOrStdin(), cmd.OutOrStdout(), account, keyType); err != nil {
					if len(accounts) == 1 {
						return err
					}
					failed++
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), err)
				}
			}
			if failed > 0 {
				return fmt.Errorf("%d of %d accounts failed", failed, len(accounts))
			}
			return nil
		})
	},
}

// probeAccount tests the host of one account with temporary keys and prints
// what it found.
func probeAccount(ctx context.Context, c client.Client, in io.Reader, out io.Writer, account client.Account) error {
	_, _ = fmt.Fprintf(out, "Testing %s\n", account)
	progress := make(chan client.ProgressAccount)
	printed := printAccountProgress(out, progress)
	info, err := c.ProbeAccount(ctx, newTerminalRequester(ctx, in, out), progress, account.Id)
	close(progress)
	<-printed
	if err != nil {
		return fmt.Errorf("could not test %s: %w", account, err)
	}
	_, _ = fmt.Fprintln(out)
	return printHostInfo(out, info)
}

// probeCmd represents the 'probe' command.
var probeCmd = &cobra.Command{
	Use:   "probe <account>",
	Short: "Test which key types and restrictions an account's host accepts",
	Long: `Tests the host of an account (id, host or user@host) with temporary keys: it
adds them to authorized_keys, logs in with each, and puts the file back exactly
as it was. It finds which key types the host accepts and the strongest
restriction of Keymaster's key that still works there; the result shows up in
'keymaster account show' and is suggested there.

Keys the host refuses count as failed logins on the host, so tools like
fail2ban may briefly block this address. The command says how many logins it
may take and asks before it starts, so it needs a terminal.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			account, err := findAccount(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return probeAccount(cmd.Context(), c, cmd.InOrStdin(), cmd.OutOrStdout(), account)
		})
	},
}

// backupFileName returns the output file for a backup, defaulting to a dated name.
func backupFileName(args []string, now time.Time) string {
	if len(args) == 0 {
		return backup.FileName("", now)
	}
	return backup.FileName(args[0], now)
}

// exportOptions reads the --audit flags of cmd.
func exportOptions(cmd *cobra.Command, now time.Time) client.ExportOptions {
	on, _ := cmd.Flags().GetBool("audit")
	days, _ := cmd.Flags().GetInt("audit-days")
	most, _ := cmd.Flags().GetInt("audit-max")
	return backup.Audit(on, days, most, now)
}

// migrateTo copies source into the database dbType/dsn, see [backup.Copy].
func migrateTo(ctx context.Context, source client.Client, dbType, dsn string, opts client.ExportOptions) error {
	target, err := newClient(config.Config{Database: config.ConfigDatabase{Type: dbType, Dsn: dsn}})
	if err != nil {
		return fmt.Errorf("could not open the target database: %w", err)
	}
	closed := false
	defer func() {
		if !closed {
			// Copy panicked
			_ = target.Close(context.WithoutCancel(ctx))
		}
	}()
	err = backup.Copy(ctx, source, target, opts)
	closed = true
	if closeErr := target.Close(context.WithoutCancel(ctx)); closeErr != nil {
		return errors.Join(err, fmt.Errorf("could not close the target database: %w", closeErr))
	}
	return err
}

// backupCmd represents the 'backup' command.
var backupCmd = &cobra.Command{
	Use:   "backup [output-file]",
	Short: "Create a compressed (zstd) JSON backup of the database",
	Long: `Writes a backup of the database: all keys, accounts (including their connector secrets), tags and rules into a
single Zstandard-compressed JSON file. With --audit the audit log is included,
trimmed with --audit-days and --audit-max.
Keep the file safe: it contains the private keys Keymaster uses to reach your hosts.

If no output file is given, keymaster-backup-YYYY-MM-DD.json.zst is used; '.zst'
is appended to a given name if missing.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		outputFile := backupFileName(args, time.Now())
		return withClient(cmd, func(c client.Client) error {
			var buf bytes.Buffer
			if err := backup.Write(cmd.Context(), c, &buf, exportOptions(cmd, time.Now())); err != nil {
				return fmt.Errorf("backup failed: %w", err)
			}
			// 0600: the backup contains private keys
			if err := os.WriteFile(outputFile, buf.Bytes(), 0o600); err != nil {
				return fmt.Errorf("could not write backup: %w", err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Backup written to %s\n", outputFile)
			return nil
		})
	},
}

// restoreCmd represents the 'restore' command.
var restoreCmd = &cobra.Command{
	Use:   "restore <backup-file.zst>",
	Short: "Restore the database from a compressed JSON backup",
	Long: `Restores the database from a backup written by 'keymaster backup' (restore).

By default only data that does not exist yet is added (keys by algorithm and
data, accounts by user and host); existing data and the audit log are kept. With
--full all existing keys, accounts, tags and rules are wiped first, and the audit log
is replaced if the backup includes one. This cannot be undone.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		full, _ := cmd.Flags().GetBool("full")
		yes, _ := cmd.Flags().GetBool("yes")
		out := cmd.OutOrStdout()

		f, err := os.Open(args[0])
		if err != nil {
			return fmt.Errorf("could not open backup: %w", err)
		}
		defer func() { _ = f.Close() }()

		if full && !yes {
			_, _ = fmt.Fprint(out, "This wipes all existing keys, accounts, tags and rules. Continue? (yes/no): ")
			if !strings.EqualFold(newTerminalRequester(cmd.Context(), cmd.InOrStdin(), out).readLine(), "yes") {
				_, _ = fmt.Fprintln(out, "Restore cancelled.")
				return nil
			}
		}

		return withClient(cmd, func(c client.Client) error {
			if err := backup.Read(cmd.Context(), c, f, full); err != nil {
				return fmt.Errorf("restore failed: %w", err)
			}
			_, _ = fmt.Fprintln(out, "Restore completed.")
			return nil
		})
	},
}

// migrateCmd represents the 'migrate' command.
var migrateCmd = &cobra.Command{
	Use:   "migrate --type <db-type> --dsn <target-dsn>",
	Short: "Copy the current database into a new one",
	Long: `Migrates the database (migrate): exports everything from the configured database and restores it into the target
database given by --type and --dsn. The target's schema is created as needed and
its keys, accounts, tags and rules are replaced (as with 'restore --full'). The audit
log is copied too, trimmed with --audit-days and --audit-max; --audit=false
leaves it out. Afterwards, point your configuration at the new database.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		targetType, _ := cmd.Flags().GetString("type")
		targetDsn, _ := cmd.Flags().GetString("dsn")
		if targetType == "" || targetDsn == "" {
			return errors.New("both --type and --dsn are required")
		}
		return withClient(cmd, func(source client.Client) error {
			if err := migrateTo(cmd.Context(), source, targetType, targetDsn, exportOptions(cmd, time.Now())); err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Migration completed. Update your configuration to use the new database.")
			return nil
		})
	},
}

// dbMaintainCmd represents the 'db-maintain' command.
var dbMaintainCmd = &cobra.Command{
	Use:   "db-maintain",
	Short: "Run database maintenance (VACUUM/OPTIMIZE) for the configured DB",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			if err := c.MaintainDatabase(cmd.Context()); err != nil {
				return fmt.Errorf("maintenance failed: %w", err)
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Maintenance completed successfully")
			return nil
		})
	},
}

// registerMaintenanceCommands defines maintenance command flags.
func registerMaintenanceCommands() {
	if rotateKeyCmd.Flags().Lookup("all") == nil {
		rotateKeyCmd.Flags().Bool("all", false, "Rotate the key of every active account")
		rotateKeyCmd.Flags().String("type", "", "Type of the new key: ed25519, ecdsa-p384, ecdsa-p256, rsa or mldsa44-ed25519 (default: same as the old key)")
	}
	if restoreCmd.Flags().Lookup("full") == nil {
		restoreCmd.Flags().Bool("full", false, "Perform a full, destructive restore (wipes all existing data first)")
		restoreCmd.Flags().BoolP("yes", "y", false, "Skip confirmation prompt")
	}
	if migrateCmd.Flags().Lookup("type") == nil {
		migrateCmd.Flags().String("type", "", "Target database type (sqlite, postgres, mysql)")
		migrateCmd.Flags().String("dsn", "", "Target database DSN")
		auditFlags(migrateCmd, true)
	}
	if backupCmd.Flags().Lookup("audit") == nil {
		auditFlags(backupCmd, false)
	}
}

// auditFlags adds the flags read by exportOptions.
func auditFlags(cmd *cobra.Command, on bool) {
	cmd.Flags().Bool("audit", on, "Include the audit log")
	cmd.Flags().Int("audit-days", 0, "Only audit entries of the last N days (0: all)")
	cmd.Flags().Int("audit-max", 0, "At most the newest N audit entries (0: all)")
}
