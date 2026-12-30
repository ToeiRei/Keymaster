// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli

package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
)

var deviceCmd = &cobra.Command{
	Use:   "device",
	Short: "Manage the devices that may use the server (add, list, lock, unlock, remove)",
	Long: `Devices reach a server started with 'keymaster serve' and log in with their
SSH key. These commands work on the server and, with its password, from a
paired device.`,
}

var deviceAddCmd = &cobra.Command{
	Use:   "add <name> <public key>",
	Short: "Pair a device by its public SSH key",
	Long: `Pairs a device. Give its public key as the line of its .pub file, as the path
of that file, or - to read the line from standard input. Prints the
fingerprint of the server, for 'keymaster profile add' on the device.`,
	Example: `  keymaster device add phone "ssh-ed25519 AAAA..."`,
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := strings.Join(args[1:], " ")
		switch {
		case key == "-":
			line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			key = line
		case !strings.Contains(key, " "):
			line, err := os.ReadFile(key)
			if err != nil {
				return fmt.Errorf("neither a public key nor the file of one: %w", err)
			}
			if strings.Contains(string(line), "PRIVATE KEY") {
				return errors.New("that is a private key; give its .pub file")
			}
			key = string(line)
		}
		return withClient(cmd, func(c client.Client) error {
			d, err := c.AddDevice(cmd.Context(), args[0], key)
			if err != nil {
				return err
			}
			fingerprint, err := c.ServerFingerprint(cmd.Context())
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Device %s added (%s)\nServer fingerprint: %s\n", d.Name, d.Fingerprint, fingerprint)
			return err
		})
	},
}

var deviceListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the paired devices and where they last logged in from",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		all, _ := cmd.Flags().GetBool("all")
		return withClient(cmd, func(c client.Client) error {
			devices, err := c.ListDevices(cmd.Context())
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(w, "ID\tNAME\tSTATE\tLAST SEEN\tADDRESS\tFINGERPRINT")
			for _, d := range devices {
				if d.Removed && !all {
					continue
				}
				state, seen := "active", "never"
				if d.Locked {
					state = "locked"
				}
				if d.Removed {
					state = "removed"
				}
				if !d.LastSeen.IsZero() {
					seen = d.LastSeen.Local().Format(time.DateTime)
				}
				_, _ = fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\n", d.Id, d.Name, state, seen, d.LastAddress, d.Fingerprint)
			}
			return w.Flush()
		})
	},
}

var deviceLockCmd = &cobra.Command{
	Use:   "lock <name>",
	Short: "Keep a device out until it is unlocked",
	Long: `Locks a device at once: its sessions end, with what they run. It stays paired,
and 'keymaster device unlock' lets it in again.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			d, err := findDevice(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := c.LockDevice(cmd.Context(), d.Id); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Device %s locked\n", d.Name)
			return err
		})
	},
}

var deviceUnlockCmd = &cobra.Command{
	Use:   "unlock <name>",
	Short: "Let a locked device in again",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withClient(cmd, func(c client.Client) error {
			d, err := findDevice(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := c.UnlockDevice(cmd.Context(), d.Id); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Device %s unlocked\n", d.Name)
			return err
		})
	},
}

var deviceRemoveCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Cut a device off, and undo what it changed with --rollback",
	Long: `Cuts a device off at once: its sessions end, with what they run.

With --rollback 2h it also undoes what the device changed in the last two
hours. It shows what that would be and asks first; the device is cut off by
then. What others changed since stays. Nothing happens on hosts until the next
deploy, and what the device did there, such as rotating keys, is listed for
you to decide. This works for a device that is removed already, too.`,
	Example: `  keymaster device remove phone --rollback 2h`,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		within, _ := cmd.Flags().GetDuration("rollback")
		yes, _ := cmd.Flags().GetBool("yes")
		if cmd.Flags().Changed("rollback") && within <= 0 {
			return errors.New("--rollback needs a time such as 2h")
		}
		out := cmd.OutOrStdout()
		return withClient(cmd, func(c client.Client) error {
			ctx := cmd.Context()
			d, err := findDevice(cmd, c, args[0])
			if err != nil {
				return err
			}
			if !d.Removed {
				if err := c.RemoveDevice(ctx, d.Id); err != nil {
					return err
				}
				_, _ = fmt.Fprintf(out, "Device %s removed\n", d.Name)
			}
			if within <= 0 {
				return nil
			}
			since := time.Now().Add(-within)
			preview, err := c.PreviewRollback(ctx, d.Id, since)
			if err != nil {
				return err
			}
			printRollback(out, preview)
			if len(preview.Undone) == 0 {
				_, _ = fmt.Fprintln(out, "Nothing to undo.")
				return nil
			}
			if !yes {
				_, _ = fmt.Fprint(out, "Undo these changes? Type yes: ")
				if !strings.EqualFold(newTerminalRequester(ctx, cmd.InOrStdin(), out).readLine(), "yes") {
					return errors.New("nothing was undone; the device stays removed")
				}
			}
			done, err := c.RollbackDevice(ctx, d.Id, since, preview.Digest)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(out, "%d values undone\n", len(done.Undone))
			if n := len(done.Accounts); n > 0 {
				_, _ = fmt.Fprintf(out, "%d accounts need a deploy before this reaches their hosts: keymaster deploy\n", n)
			}
			return nil
		})
	},
}

// findDevice finds a device by name, the paired one before removed ones, or
// by id.
func findDevice(cmd *cobra.Command, c client.Client, name string) (client.Device, error) {
	devices, err := c.ListDevices(cmd.Context())
	if err != nil {
		return client.Device{}, err
	}
	for _, d := range devices {
		if strings.EqualFold(d.Name, name) {
			return d, nil
		}
	}
	for _, d := range devices {
		if strconv.Itoa(int(d.Id)) == name {
			return d, nil
		}
	}
	return client.Device{}, fmt.Errorf("no device %q", name)
}

func printRollback(w io.Writer, r client.Rollback) {
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		_, _ = fmt.Fprintln(w, title)
		for _, line := range lines {
			_, _ = fmt.Fprintln(w, "  "+line)
		}
	}
	changes := func(list []client.AuditChange) []string {
		lines := make([]string, len(list))
		for i, ch := range list {
			lines[i] = auditdisplay.Change(ch)
		}
		return lines
	}
	section("To undo:", changes(r.Undone))
	section("To keep, as others changed or use it since:", changes(r.Kept))
	hosts := make([]string, len(r.OnHosts))
	for i, l := range r.OnHosts {
		hosts[i] = l.Timestamp.Local().Format(time.DateTime) + "  " + l.Action + "  " + l.Details.String()
	}
	section("Cannot be undone, look at them yourself:", hosts)
}

var serverPasswordCmd = &cobra.Command{
	Use:   "password",
	Short: "Set the password or PIN that devices need for critical changes",
	Long: `Sets the password or PIN that paired devices have to give before they can hand
out access or secrets, such as adding keys or rules, or making a backup. Ten
wrong ones in a row lock a device. Without a terminal it is read from standard
input. With --remove there is none, and devices cannot do these things. Either
way, all passkeys of the admin UI are removed.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		remove, _ := cmd.Flags().GetBool("remove")
		password := ""
		if !remove {
			var err error
			if password, err = newPassword(cmd.InOrStdin()); err != nil {
				return err
			}
		}
		return withClient(cmd, func(c client.Client) error {
			if err := c.SetServerPassword(cmd.Context(), password); err != nil {
				return err
			}
			done := "Password set"
			if remove {
				done = "Password removed"
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), done)
			return err
		})
	},
}

// newPassword asks twice, or reads a line without a terminal.
func newPassword(in io.Reader) (string, error) {
	password, err := readSecret("New password: ")
	if errors.Is(err, errNoTerminal) {
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		password = strings.TrimRight(line, "\r\n")
	} else if err != nil {
		return "", err
	} else if again, err := readSecret("Again: "); err != nil {
		return "", err
	} else if again != password {
		return "", errors.New("the passwords differ")
	}
	if password == "" {
		return "", errors.New("no password given; --remove removes it")
	}
	return password, nil
}

func registerDeviceCommands() {
	if deviceListCmd.Flags().Lookup("all") == nil {
		deviceListCmd.Flags().Bool("all", false, "Include removed devices")
		deviceRemoveCmd.Flags().Duration("rollback", 0, "Undo what the device changed within this time, such as 2h")
		deviceRemoveCmd.Flags().Bool("yes", false, "Do not ask before undoing")
		serverPasswordCmd.Flags().Bool("remove", false, "Remove the password")
	}
	deviceCmd.AddCommand(deviceAddCmd, deviceListCmd, deviceLockCmd, deviceUnlockCmd, deviceRemoveCmd)
	for _, c := range deviceCmd.Commands() {
		applyDefaultFlags(c)
	}
}
