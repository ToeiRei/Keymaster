// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli

package cli

import (
	"fmt"
	"net"
	"net/url"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/client"
)

var serverAdminCmd = &cobra.Command{
	Use:   "admin",
	Short: "Print a link that opens the server's admin UI in a browser",
	Long: `Prints a link to the admin UI of the server, where you manage its devices and
see who uses it. The link logs one browser in, within a minute. It works on the
server and, with its password, from a paired device; the browser has to be on
the server or in one of its trusted_networks.

The admin UI is work in progress and bare bones for now.

The server has an admin UI if admin_listen is set in the server section of its
config, for example to 127.0.0.1:8444.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return withClient(cmd, func(c client.Client) error {
			l, err := client.CreateAdminLink(cmd.Context(), c)
			if err != nil {
				return err
			}
			address, err := adminAddress(l, appConfig.Remote.URL)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), address)
			return err
		})
	},
}

// adminAddress is the link for the browser. A server that listens on all of
// its addresses is where this device found it, at server, or here.
func adminAddress(l client.AdminLink, server string) (string, error) {
	u, err := url.Parse(l.URL)
	if err != nil {
		return "", err
	}
	if u.Hostname() == "" {
		host := "localhost"
		if s, err := url.Parse(server); err == nil && s.Hostname() != "" {
			host = s.Hostname()
		}
		u.Host = net.JoinHostPort(host, u.Port())
	}
	u.Fragment = "login=" + l.Code
	return u.String(), nil
}
