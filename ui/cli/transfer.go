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

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
)

var transferCmd = &cobra.Command{
	Use:   "transfer",
	Short: "Transfer an account to another Keymaster instance",
	Long:  "Create a temporary private key for transfer to another instance.",
}

var transferCreateCmd = &cobra.Command{
	Use:   "create <account>",
	Short: "Create a one-time transfer key and deactivate the account",
	Long: `Install a temporary key and deactivate the account on this instance.
Use the private key to add the same account on the receiving instance. The
key grants access to the host: transfer it securely and remove any saved copy
after onboarding. The receiving instance replaces it with its own key.

The key expires on the host after --ttl (default 24h, at most 720h).
The private key is written to stdout, or to a new file with --out.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := cmd.Flags().GetString("out")
		if err != nil {
			return err
		}
		ttl, err := cmd.Flags().GetDuration("ttl")
		if err != nil {
			return err
		}
		return withClient(cmd, func(c client.Client) error {
			account, err := findAccount(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return exportTransferKey(cmd.Context(), c, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr(), account, ttl, path)
		})
	},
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
	err := c.CreateAccountTransfer(ctx, newTerminalRequester(ctx, in, status), progress, account.Id, ttl, writer)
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

func registerTransferCommands() {
	if transferCreateCmd.Flags().Lookup("out") == nil {
		transferCreateCmd.Flags().StringP("out", "o", "", "Write the private key to a new file")
	}
	if transferCreateCmd.Flags().Lookup("ttl") == nil {
		transferCreateCmd.Flags().Duration("ttl", client.DefaultTransferTTL, "How long the transfer key stays valid on the host")
	}
	applyDefaultFlags(transferCreateCmd)
	transferCmd.AddCommand(transferCreateCmd)
}
