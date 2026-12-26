// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli && !noserver

package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
	"golang.org/x/crypto/ssh"
)

// keyFile writes a new private key and returns its path and public line.
func keyFile(t *testing.T, passphrase string) (string, string) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(private, "", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "id")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	line, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return path, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(line)))
}

// serving runs "keymaster serve" for cfg in this process and returns its
// address, its fingerprint and how to stop it.
func serving(t *testing.T, cfg config.Config, b *backend) (address, fingerprint string, stop func() error) {
	t.Helper()
	was := appConfig
	appConfig = cfg
	t.Cleanup(func() { appConfig = was })
	f, err := newFront(cfg.Server)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	f.started = func(a, p string) { address, fingerprint = a, p; close(started) }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runBackend(ctx, b.at.name, buildID(), f) }()
	select {
	case <-started:
	case err := <-done:
		cancel()
		t.Fatalf("serve: %v", err)
	}
	stopped := false
	stop = func() error {
		if stopped {
			return nil
		}
		stopped = true
		cancel()
		return <-done
	}
	t.Cleanup(func() { _ = stop() })
	return address, fingerprint, stop
}

func TestServeOffersTheDatabaseToPairedDevices(t *testing.T) {
	cfg, b := backendFor(t)
	cfg.Server = config.ConfigServer{Listen: "127.0.0.1:0", Path: "/keymaster/"}
	address, fingerprint, stop := serving(t, cfg, b)

	identity, line := keyFile(t, "")
	far := cfg
	far.Database = config.ConfigDatabase{}
	far.Remote = config.ConfigRemote{URL: "https://" + address + "/keymaster", Fingerprint: fingerprint, Identity: identity}
	if _, err := newClient(t.Context(), far); !errors.Is(err, client.ErrDeviceUnknown) {
		t.Fatalf("unpaired: %v", err)
	}

	local := connect(t, cfg)
	if _, err := local.AddDevice(t.Context(), "phone", line); err != nil {
		t.Fatal(err)
	}
	if err := local.SetServerPassword(t.Context(), "correct horse"); err != nil {
		t.Fatal(err)
	}
	phone := connect(t, far)
	if _, err := phone.ListAccounts(t.Context()); err != nil {
		t.Errorf("list: %v", err)
	}
	// no terminal to ask on
	if err := phone.SetServerPassword(t.Context(), "stolen"); !errors.Is(err, client.ErrPasswordNeeded) {
		t.Errorf("critical without the password: %v", err)
	}
	client.OnPassword(phone, func(context.Context, error) (string, error) { return "correct horse", nil })
	if _, err := phone.AddPublicKey(t.Context(), client.NewPublicKey{Data: line, Comment: "x"}); err != nil {
		t.Errorf("critical with the password: %v", err)
	}

	if s := status(t, b); !s.Serving || s.Closing {
		t.Errorf("status %+v", s)
	}
	check := func() error {
		return runProfiles(t, "--database.type", cfg.Database.Type, "--database.dsn", cfg.Database.Dsn, "server", "status", "--check")
	}
	if err := check(); err != nil {
		t.Errorf("health check: %v", err)
	}
	closed(t, phone)
	closed(t, local)
	if stopped, err := b.stop(t.Context(), false); stopped || err != nil {
		t.Errorf("a frontend stopped the server: %v, %v", stopped, err)
	}
	if err := stop(); err != nil {
		t.Errorf("stop: %v", err)
	}
	if err := check(); err == nil {
		t.Error("health check of a stopped server")
	}
}

func TestServerSettingsAreChecked(t *testing.T) {
	for want, s := range map[string]config.ConfigServer{
		"second_factor":    {SecondFactor: "maybe"},
		"tls is":           {TLS: "on"},
		"tls_cert":         {TLS: "files"},
		"trusted_networks": {TrustedNetworks: []string{"home"}},
		"trusted_proxies":  {TrustedProxies: []string{"10.0.0.1/99"}},
	} {
		if _, err := newFront(s); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %s", s, err, want)
		}
	}
	f, err := newFront(config.ConfigServer{TrustedNetworks: []string{" 192.168.1.7/24", "", "::1"}})
	if err != nil || len(f.rules.TrustedNetworks) != 2 || f.rules.TrustedNetworks[0].String() != "192.168.1.0/24" ||
		f.rules.NoSecondFactor || f.settings.TLS != "self" || f.settings.Listen != defaultListen {
		t.Errorf("%+v, %v", f, err)
	}
}

func TestDeviceKeysFromFiles(t *testing.T) {
	path, line := keyFile(t, "")
	for _, identity := range []string{path, path + ".pub"} {
		k, err := deviceKey(identity)
		if err != nil || strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k.PublicKey()))) != line {
			t.Errorf("%s: %v", identity, err)
		}
	}
	locked, _ := keyFile(t, "secret")
	if _, err := deviceKey(locked); err == nil || !strings.Contains(err.Error(), "ssh-add") {
		t.Errorf("encrypted without a terminal: %v", err)
	}
	if _, err := deviceKey(filepath.Join(t.TempDir(), "none")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

func TestAProfileForAServer(t *testing.T) {
	cfg, b := backendFor(t)
	cfg.Server.Listen = "127.0.0.1:0"
	address, fingerprint, _ := serving(t, cfg, b)
	identity, line := keyFile(t, "")
	path, _ := profilesConfig(t, "default_profile: a\n")

	// not confirmed
	if err := runProfiles(t, "--config", path, "profile", "add", "home", "--server", "https://"+address, "--identity", identity); err == nil {
		t.Error("added without a yes")
	}
	out, err := runProfilesOutput(t, "--config", path, "profile", "add", "home", "--server", "https://"+address, "--identity", identity, "--fingerprint", fingerprint)
	if err != nil || !strings.Contains(out, `device add <name> "`+line+`"`) {
		t.Fatalf("add: %v\n%s", err, out)
	}
	// a frontend that leaves the fingerprint out learns it, but nothing is saved
	put := profileStore().Put("", profileEntry{Name: "again", Type: serverType, DSN: "https://" + address, Identity: identity})
	if put == nil || !strings.Contains(put.Error(), fingerprint) {
		t.Errorf("put without a fingerprint: %v", put)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); !strings.Contains(s, fingerprint) || strings.Contains(s, "again") {
		t.Errorf("config:\n%s", s)
	}
	if _, err := runProfilesOutput(t, "--config", path, "--profile", "home", "server", "status"); err == nil || !strings.Contains(err.Error(), "elsewhere") {
		t.Errorf("server status of a server profile: %v", err)
	}
}

func TestTheDSNComesFromAFile(t *testing.T) {
	path, dir := profilesConfig(t, "default_profile: a\n")
	secret := filepath.Join(dir, "dsn")
	other := filepath.Join(dir, "other.db")
	if err := os.WriteFile(secret, []byte(other+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envDSNFile, secret)
	if err := runProfiles(t, "--config", path, "account", "list"); err != nil {
		t.Fatal(err)
	}
	if appConfig.Database.Dsn != other || activeProfile != "" {
		t.Errorf("used %q, profile %q", appConfig.Database.Dsn, activeProfile)
	}
	if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), "other.db") {
		t.Errorf("saved: %v\n%s", err, data)
	}
	t.Setenv("KEYMASTER_DATABASE_DSN", "x.db")
	if err := runProfiles(t, "--config", path, "account", "list"); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Errorf("both: %v", err)
	}
	t.Setenv("KEYMASTER_DATABASE_DSN", "")
	t.Setenv(envDSNFile, secret+".gone")
	if err := runProfiles(t, "--config", path, "account", "list"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
}
