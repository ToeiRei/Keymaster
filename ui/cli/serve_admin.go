// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli && !noserver

package cli

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/server"
	"github.com/toeirei/keymaster/v2/web"
)

// checkAdmin checks the settings of the admin UI.
func (f *front) checkAdmin() error {
	s := f.settings
	if s.AdminListen == "" {
		return nil
	}
	if web.Admin() == nil {
		return errors.New("this build of Keymaster has no admin UI (server.admin_listen)")
	}
	if _, _, err := net.SplitHostPort(s.AdminListen); err != nil {
		return fmt.Errorf("server.admin_listen is %q: use an address such as 127.0.0.1:8444", s.AdminListen)
	}
	if s.AdminURL != "" {
		if u, err := url.Parse(s.AdminURL); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("server.admin_url: use an address such as https://keys.example.net/admin/")
		}
	}
	return nil
}

// adminTLS is how the admin UI encrypts. On this machine only, it need not,
// and browsers would warn about a certificate of our own.
func (f *front) adminTLS() string {
	host, _, _ := net.SplitHostPort(f.settings.AdminListen)
	ip, err := netip.ParseAddr(host)
	if f.settings.TLS == "self" && (host == "localhost" || err == nil && ip.Unmap().IsLoopback()) {
		return "off"
	}
	return f.settings.TLS
}

// adminURL is where browsers find the UI that listens at address.
func (f *front) adminURL(address string) string {
	if f.settings.AdminURL != "" {
		return strings.TrimSuffix(f.settings.AdminURL, "/") + "/"
	}
	host, port, _ := net.SplitHostPort(address)
	if ip, err := netip.ParseAddr(host); err == nil && ip.IsUnspecified() {
		host = ""
	}
	scheme := "https"
	if f.adminTLS() == "off" {
		scheme = "http"
	}
	return scheme + "://" + net.JoinHostPort(host, port) + "/"
}

// serverName is what the admin UI calls this server. The hostname of a
// container is a random id, so there it is the profile, or else the type of
// the database.
func serverName(container bool) string {
	if container {
		return cmp.Or(activeProfile, appConfig.Database.Type)
	}
	name, _ := os.Hostname()
	return name
}

// openAdmin starts the admin UI if there is to be one.
func (f *front) openAdmin(ctx context.Context, c *core.Core, api *server.Server, failed func()) (stop func(), err error) {
	if f.settings.AdminListen == "" {
		return func() {}, nil
	}
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", f.settings.AdminListen)
	if err != nil {
		return nil, fmt.Errorf("server.admin_listen: %w", err)
	}
	link := f.adminURL(listener.Addr().String())
	handler, err := api.Admin(server.Admin{
		Gate: c, Files: web.Admin(), TrustedNetworks: f.rules.TrustedNetworks, TrustedProxies: f.rules.TrustedProxies,
		URL: link, Encrypted: strings.HasPrefix(link, "https:"), PasskeyFile: f.settings.AdminPasskeyFile,
		Version: buildvars.Full, NoSecondFactor: f.rules.NoSecondFactor, NotEncrypted: f.settings.TLS == "off", Settings: f.shown(), Name: serverName(inContainer()), Backups: f.adminBackups(),
		Database: f.adminDatabase(c, failed), Logs: adminLogs(logFile(ctx)),
	})
	if err != nil {
		return nil, errors.Join(err, listener.Close())
	}
	return f.serve(listener, f.adminTLS(), func() (tls.Certificate, error) { return server.BrowserCertificate() }, handler, failed)
}

// shown are the settings the admin UI shows: none is a secret.
func (f *front) shown() []server.Setting {
	s := f.settings
	one := func(name, value string) server.Setting {
		if value == "" {
			return server.Setting{Name: name}
		}
		return server.Setting{Name: name, Values: []string{value}}
	}
	days := cmp.Or(s.KeepChangesDays, core.DefaultKeepChanges)
	var every, keep string
	if f.backups != nil {
		every, keep = f.backups.every.String(), strconv.Itoa(f.backups.keep)
	}
	return []server.Setting{
		one("database.type", appConfig.Database.Type),
		one("server.listen", s.Listen), one("server.path", s.Path),
		one("server.tls", s.TLS), one("server.tls_cert", s.TLSCert), one("server.tls_key", s.TLSKey),
		one("server.second_factor", cmp.Or(s.SecondFactor, "required")),
		one("server.password_every", cmp.Or(f.rules.PasswordEvery, server.DefaultPasswordEvery).String()),
		{Name: "server.rotate_all", Values: s.RotateAll},
		{Name: "server.trusted_networks", Values: s.TrustedNetworks}, {Name: "server.trusted_proxies", Values: s.TrustedProxies},
		one("server.keep_changes_days", strconv.Itoa(days)),
		one("server.admin_listen", s.AdminListen), one("server.admin_url", s.AdminURL),
		one("server.backup.dir", s.Backup.Dir), one("server.backup.every", every), one("server.backup.keep", keep),
	}
}
