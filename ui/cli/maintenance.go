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

	stdlog "log"

	"github.com/klauspost/compress/zstd"
	"github.com/toeirei/keymaster/v2/client"
	bun "github.com/toeirei/keymaster/v2/client/bunrewrite"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/urfave/cli/v3"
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

// rotateAccountKey rotates the Keymaster key of one account and reports the result.
func rotateAccountKey(ctx context.Context, c client.Client, in io.Reader, out io.Writer, account client.Account) error {
	_, _ = fmt.Fprintf(out, "Rotating key for %s\n", account)
	progress := make(chan client.ProgressAccount)
	printed := printAccountProgress(out, progress)
	err := c.RotateAccountKey(ctx, newTerminalRequester(in, out), progress, account.Id)
	close(progress)
	<-printed
	if err != nil {
		return fmt.Errorf("could not rotate key for %s: %w", account, err)
	}
	_, _ = fmt.Fprintf(out, "%s: key rotated\n", account)
	return nil
}

func (a *app) rotateKeyCmd() *cli.Command {
	return &cli.Command{
		Name:      "rotate-key",
		ArgsUsage: "<account>",
		Usage:     "Rotate the key Keymaster uses to reach an account",
		Description: `Generates a new key pair for the account (id, host or user@host), installs it
on the host, verifies that it can log in and only then replaces the stored key.
If anything fails the host and the stored key stay as they were.

Use --all to rotate every active account; failures do not stop the others.`,
		ArgValidator: argsRange(0, 1),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "all", Usage: "Rotate the key of every active account"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args := cmd.Args().Slice()
			if cmd.Bool("all") == (len(args) == 1) {
				return errors.New("specify exactly one of <account> or --all")
			}
			out := stdout(cmd)
			return a.withClient(ctx, func(c client.Client) error {
				accounts, err := selectAccounts(ctx, c, args, activeAccounts(c))
				if err != nil {
					return err
				}
				failed := 0
				for _, account := range accounts {
					if err := rotateAccountKey(ctx, c, stdin(cmd), out, account); err != nil {
						if len(accounts) == 1 {
							return err
						}
						failed++
						_, _ = fmt.Fprintln(out, err)
					}
				}
				if failed > 0 {
					return fmt.Errorf("%d of %d accounts failed", failed, len(accounts))
				}
				return nil
			})
		},
	}
}

// backupFileName returns the output file for a backup, defaulting to a dated name.
func backupFileName(args []string, now time.Time) string {
	if len(args) == 0 {
		return fmt.Sprintf("keymaster-backup-%s.json.zst", now.Format("2006-01-02"))
	}
	if strings.HasSuffix(args[0], ".zst") {
		return args[0]
	}
	return args[0] + ".zst"
}

// writeBackup writes a zstd-compressed snapshot of c to w.
func writeBackup(ctx context.Context, c client.Client, w io.Writer) error {
	zw, err := zstd.NewWriter(w)
	if err != nil {
		return err
	}
	if err := c.ExportData(ctx, zw); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

// readBackup imports a zstd-compressed snapshot from r into c.
func readBackup(ctx context.Context, c client.Client, r io.Reader, full bool) error {
	zr, err := zstd.NewReader(r)
	if err != nil {
		return err
	}
	defer zr.Close()
	return c.ImportData(ctx, zr, full)
}

func (a *app) backupCmd() *cli.Command {
	return &cli.Command{
		Name:      "backup",
		ArgsUsage: "[output-file]",
		Usage:     "Create a compressed (zstd) JSON backup of the database",
		Description: `Writes a backup of the database: all keys, accounts (including their connector secrets) and links into a
single Zstandard-compressed JSON file. The audit log is not included.
Keep the file safe: it contains the private keys Keymaster uses to reach your hosts.

If no output file is given, keymaster-backup-YYYY-MM-DD.json.zst is used; '.zst'
is appended to a given name if missing.`,
		ArgValidator: argsRange(0, 1),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			outputFile := backupFileName(cmd.Args().Slice(), time.Now())
			return a.withClient(ctx, func(c client.Client) error {
				var buf bytes.Buffer
				if err := writeBackup(ctx, c, &buf); err != nil {
					return fmt.Errorf("backup failed: %w", err)
				}
				// 0600: the backup contains private keys
				if err := os.WriteFile(outputFile, buf.Bytes(), 0o600); err != nil {
					return fmt.Errorf("could not write backup: %w", err)
				}
				_, _ = fmt.Fprintf(stdout(cmd), "Backup written to %s\n", outputFile)
				return nil
			})
		},
	}
}

func (a *app) restoreCmd() *cli.Command {
	return &cli.Command{
		Name:      "restore",
		ArgsUsage: "<backup-file.zst>",
		Usage:     "Restore the database from a compressed JSON backup",
		Description: `Restores the database from a backup written by 'keymaster backup' (restore).

By default only data that does not exist yet is added (keys by algorithm and
data, accounts by user and host); existing data is kept. With --full all existing keys,
accounts and links are wiped first. This cannot be undone.`,
		ArgValidator: exactArgs(1),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "full", Usage: "Perform a full, destructive restore (wipes all existing data first)"},
			&cli.BoolFlag{Name: "yes", Aliases: []string{"y"}, Usage: "Skip confirmation prompt"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			full := cmd.Bool("full")
			out := stdout(cmd)

			f, err := os.Open(cmd.Args().First())
			if err != nil {
				return fmt.Errorf("could not open backup: %w", err)
			}
			defer func() { _ = f.Close() }()

			if full && !cmd.Bool("yes") {
				_, _ = fmt.Fprint(out, "This wipes all existing keys, accounts and links. Continue? (yes/no): ")
				if !strings.EqualFold(newTerminalRequester(stdin(cmd), out).readLine(), "yes") {
					_, _ = fmt.Fprintln(out, "Restore cancelled.")
					return nil
				}
			}

			return a.withClient(ctx, func(c client.Client) error {
				if err := readBackup(ctx, c, f, full); err != nil {
					return fmt.Errorf("restore failed: %w", err)
				}
				_, _ = fmt.Fprintln(out, "Restore completed.")
				return nil
			})
		},
	}
}

func (a *app) migrateCmd() *cli.Command {
	return &cli.Command{
		Name:  "migrate",
		Usage: "Copy the current database into a new one",
		Description: `Migrates the database (migrate): exports everything from the configured database and restores it into the target
database given by --type and --dsn. The target's schema is created as needed and
its keys, accounts and links are replaced (as with 'restore --full').
Afterwards, point your configuration at the new database.`,
		ArgValidator: exactArgs(0),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "type", Usage: "Target database type (" + strings.Join(config.DatabaseTypes, ", ") + ")"},
			&cli.StringFlag{Name: "dsn", Usage: "Target database DSN"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			target := config.Config{Database: config.ConfigDatabase{Type: cmd.String("type"), Dsn: cmd.String("dsn")}}
			if target.Database.Type == "" || target.Database.Dsn == "" {
				return errors.New("both --type and --dsn are required")
			}
			return a.withClient(ctx, func(source client.Client) error {
				var buf bytes.Buffer
				if err := source.ExportData(ctx, &buf); err != nil {
					return fmt.Errorf("could not export the current database: %w", err)
				}

				dst, err := bun.NewBunClient(target, stdlog.New(io.Discard, "", 0), a.auditReferrer())
				if err != nil {
					return fmt.Errorf("could not open the target database: %w", err)
				}
				defer func() { _ = dst.Close(ctx) }()

				if err := dst.ImportData(ctx, &buf, true); err != nil {
					return fmt.Errorf("could not import into the target database: %w", err)
				}
				_, _ = fmt.Fprintln(stdout(cmd), "Migration completed. Update your configuration to use the new database.")
				return nil
			})
		},
	}
}

func (a *app) dbMaintainCmd() *cli.Command {
	return &cli.Command{
		Name:         "db-maintain",
		Usage:        "Run database maintenance (VACUUM/OPTIMIZE) for the configured DB",
		ArgValidator: exactArgs(0),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return a.withClient(ctx, func(c client.Client) error {
				if err := c.MaintainDatabase(ctx); err != nil {
					return fmt.Errorf("maintenance failed: %w", err)
				}
				_, _ = fmt.Fprintln(stdout(cmd), "Maintenance completed successfully")
				return nil
			})
		},
	}
}
