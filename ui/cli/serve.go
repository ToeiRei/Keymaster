// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli && !noserver

package cli

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/server"
	"github.com/toeirei/keymaster/v2/util/ipc"
	"golang.org/x/crypto/ssh"
)

const defaultListen = ":8443"

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Offer the database to paired devices over the network",
	Long: `Runs the server that other devices connect to, until it is stopped. Frontends
on this machine and of this user go on using the database through it.

Devices log in with an SSH key: pair them with 'keymaster device add', and set
the password they need for critical changes with 'keymaster server password'.
On the device, 'keymaster profile add <name> --server https://...' connects.

The server section of the config, or KEYMASTER_SERVER_... in the environment,
holds the other settings: tls (self, files or off), tls_cert, tls_key, path,
second_factor (required or off), password_every (such as 8h), rotate_all,
trusted_networks, trusted_proxies, keep_changes_days, admin_listen, admin_url,
admin_passkey_file, and backup.dir, backup.every and backup.keep for backups the server makes by itself.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		settings := appConfig.Server
		if cmd.Flags().Changed("listen") {
			settings.Listen, _ = cmd.Flags().GetString("listen")
		}
		at, err := configuredEndpoint()
		if err != nil {
			return err
		}
		front, err := newFront(settings)
		if err != nil {
			return err
		}
		front.databaseSetBy = databaseSetBy(cmd)
		front.started = func(address, fingerprint string) {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "listening on %s\nfingerprint: %s\n", address, fingerprint)
		}
		switch stopped, err := newBackend(appConfig, at).stop(cmd.Context(), false); {
		case errors.Is(err, ipc.ErrNotRunning):
		case err != nil:
			return err
		case !stopped:
			return errors.New("the database is in use by another frontend or server of yours; see 'keymaster server status'")
		}
		if err := runBackend(cmd.Context(), at.name, buildID(), front); err != nil || !front.moved.Load() {
			return err
		}
		return errMoved
	},
}

func registerServeCommand() {
	if serveCmd.Flags().Lookup("listen") == nil {
		serveCmd.Flags().String("listen", defaultListen, "Address to listen on")
	}
	applyDefaultFlags(serveCmd)
}

// front is the way in for other devices.
type front struct {
	settings config.ConfigServer
	rules    server.Remote
	files    *server.Files
	backups  *backupFolder
	// databaseSetBy is what overrides the profiles, see [databaseSetBy].
	databaseSetBy string
	// moved tells that the server ends to start on another database.
	moved atomic.Bool
	// started hears where it listens and its fingerprint.
	started func(address, fingerprint string)
}

// prefixes reads addresses and networks.
func prefixes(setting string, list []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range list {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, addrErr := netip.ParseAddr(s)
			if addrErr != nil {
				return nil, fmt.Errorf("server.%s: %q is neither a network such as 192.168.1.0/24 nor an address", setting, s)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// newFront checks the settings before anything is opened.
func newFront(s config.ConfigServer) (*front, error) {
	f := &front{settings: s}
	f.rules.RotateAll = s.RotateAll
	if f.settings.Listen == "" {
		f.settings.Listen = defaultListen
	}
	if f.settings.TLS == "" {
		f.settings.TLS = "self"
	}
	if p := strings.Trim(s.Path, "/"); p != "" {
		f.settings.Path = "/" + p
	} else {
		f.settings.Path = ""
	}
	var err error
	if f.rules.TrustedNetworks, err = prefixes("trusted_networks", s.TrustedNetworks); err != nil {
		return nil, err
	}
	if f.rules.TrustedProxies, err = prefixes("trusted_proxies", s.TrustedProxies); err != nil {
		return nil, err
	}
	switch s.SecondFactor {
	case "", "required":
	case "off":
		f.rules.NoSecondFactor = true
	default:
		return nil, fmt.Errorf("server.second_factor is %q: use required or off", s.SecondFactor)
	}
	if s.PasswordEvery != "" {
		if f.rules.PasswordEvery, err = time.ParseDuration(s.PasswordEvery); err != nil || f.rules.PasswordEvery <= 0 {
			return nil, fmt.Errorf("server.password_every is %q: use a time such as 8h or 30m", s.PasswordEvery)
		}
	}
	if !slices.Contains(config.TLSModes, f.settings.TLS) {
		return nil, fmt.Errorf("server.tls is %q: use one of %s", s.TLS, strings.Join(config.TLSModes, ", "))
	}
	if f.settings.TLS == "files" {
		if s.TLSCert == "" || s.TLSKey == "" {
			return nil, errors.New("server.tls files needs server.tls_cert and server.tls_key")
		}
		if f.files, err = server.CertificateFiles(s.TLSCert, s.TLSKey); err != nil {
			return nil, fmt.Errorf("the certificate of the server: %w", err)
		}
	}
	if f.backups, err = newBackupFolder(s.Backup); err != nil {
		return nil, err
	}
	return f, f.checkAdmin()
}

// open starts to serve api to other devices and returns how to stop.
func (f *front) open(ctx context.Context, c *core.Core, api *server.Server, failed func()) (stop func(), err error) {
	f.rules.Gate = c
	handler, err := api.Remote(ctx, f.rules)
	if err != nil {
		return nil, err
	}
	if f.settings.Path != "" {
		handler = http.StripPrefix(f.settings.Path, handler)
	}
	key, err := c.ServerKey(ctx)
	if err != nil {
		return nil, err
	}
	public, err := ssh.NewPublicKey(key.Public())
	if err != nil {
		return nil, err
	}
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", f.settings.Listen)
	if err != nil {
		return nil, err
	}
	stopDevices, err := f.serve(listener, f.settings.TLS, func() (tls.Certificate, error) { return server.Certificate(key) }, handler, failed)
	if err != nil {
		return nil, err
	}
	stopAdmin, err := f.openAdmin(ctx, c, api, failed)
	if err != nil {
		stopDevices()
		return nil, err
	}
	f.notices(ctx, c)
	stopBackups := f.backups.start(c)
	if f.started != nil {
		f.started(listener.Addr().String(), ssh.FingerprintSHA256(public))
	}
	return func() { stopBackups(); stopAdmin(); stopDevices() }, nil
}

// serve serves handler, encrypted as mode says; self makes the certificate
// for "self".
func (f *front) serve(listener net.Listener, mode string, self func() (tls.Certificate, error), handler http.Handler, failed func()) (stop func(), err error) {
	web := &http.Server{
		Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		// strangers could fill the log
		ErrorLog: slog.NewLogLogger(slog.DiscardHandler, slog.LevelDebug),
	}
	switch mode {
	case "self":
		certificate, err := self()
		if err != nil {
			return nil, errors.Join(err, listener.Close())
		}
		web.TLSConfig.Certificates = []tls.Certificate{certificate}
	case "files":
		web.TLSConfig.GetCertificate = f.files.Get
	}
	go func() {
		var err error
		if mode == "off" {
			err = web.Serve(listener)
		} else {
			err = web.ServeTLS(listener, "", "")
		}
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server stopped listening")
			failed()
		}
	}()
	return func() { _ = web.Close() }, nil
}

// notices tells about settings that someone should know of.
func (f *front) notices(ctx context.Context, c *core.Core) {
	if f.settings.TLS == "off" {
		slog.WarnContext(ctx, "the server does not encrypt (tls: off); only a proxy that does may reach it")
	}
	if f.rules.NoSecondFactor {
		slog.WarnContext(ctx, "the second factor is off: every paired device can change everything")
	} else if has, err := c.HasServerPassword(ctx); err == nil && !has {
		slog.WarnContext(ctx, "no server password is set, so other devices cannot make critical changes; set it with 'keymaster server password'")
	}
}
