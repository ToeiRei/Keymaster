// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/urfave/cli/v3"
)

func (a *app) transferCmd() *cli.Command {
	return &cli.Command{
		Name:        "transfer",
		Usage:       "Transfer an account to another Keymaster instance",
		Description: "Create a temporary private key for transfer to another instance.",
		Commands: []*cli.Command{{
			Name:      "create",
			ArgsUsage: "<account>",
			Usage:     "Create a one-time transfer key and deactivate the account",
			Description: `Install a temporary key and deactivate the account on this instance.
Use the private key to add the same account on the receiving instance. The
key grants access to the host: transfer it securely and remove any saved copy
after onboarding. The receiving instance replaces it with its own key.

The key expires on the host after --ttl (default 24h, at most 720h).
The private key is written to stdout, or to a new file with --out.`,
			ArgValidator: exactArgs(1),
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "out", Aliases: []string{"o"}, Usage: "Write the private key to a new file"},
				&cli.DurationFlag{Name: "ttl", Value: client.DefaultTransferTTL, Usage: "How long the transfer key stays valid on the host"},
			},
			Action: func(ctx context.Context, cmd *cli.Command) error {
				return a.withClient(ctx, func(c client.Client) error {
					account, err := findAccount(ctx, c, cmd.Args().First())
					if err != nil {
						return err
					}
					return exportTransferKey(ctx, c, stdin(cmd), stdout(cmd), stderr(cmd), account, cmd.Duration("ttl"), cmd.String("out"))
				})
			},
		}},
	}
}

type syncedTransferFile struct{ *os.File }

func (f syncedTransferFile) Write(p []byte) (int, error) {
	n, err := f.File.Write(p)
	if err != nil {
		return n, err
	}
	return n, f.Sync()
}

func exportTransferKey(ctx context.Context, c client.Client, in io.Reader, out, status io.Writer, account client.Account, ttl time.Duration, path string) error {
	var file *os.File
	writer := out
	if path != "" {
		var err error
		file, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("could not create transfer key file: %w", err)
		}
		writer = syncedTransferFile{file}
	}
	progress := make(chan client.ProgressAccount)
	printed := printAccountProgress(status, progress)
	err := c.CreateAccountTransfer(ctx, newTerminalRequester(in, status), progress, account.Id, ttl, writer)
	close(progress)
	<-printed
	if file != nil {
		closeErr := file.Close()
		if err != nil {
			if removeErr := os.Remove(path); removeErr != nil {
				err = errors.Join(err, fmt.Errorf("could not remove incomplete transfer key file: %w", removeErr))
			}
		}
		if closeErr != nil {
			err = errors.Join(err, fmt.Errorf("could not close transfer key file: %w", closeErr))
		}
	}
	if err != nil {
		return fmt.Errorf("could not create transfer key: %w", err)
	}
	_, err = fmt.Fprintln(status, "Account deactivated. Transfer the private key securely and use it to add the account on the receiving instance.")
	return err
}
