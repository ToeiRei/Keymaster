// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"fmt"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
)

// What the connector recorded at the last login reaches the account lists
// (a server other than OpenSSH) and the details; a cache that does not parse
// or a connector that records nothing describes nothing.
func TestAccountsDescribeTheirHost(t *testing.T) {
	ctx := context.Background()
	c, _ := newSeededClient(t, 1, 0) // account 1 uses the mock connector
	account, err := c.CreateAccount(ctx, "root", "router.example", 22, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)})
	if err != nil {
		t.Fatal(err)
	}
	setCache := func(raw string) {
		t.Helper()
		if _, err := c.bun.ExecContext(ctx, "UPDATE accounts SET connector_cache = ? WHERE id = ?", raw, int(account.Id)); err != nil {
			t.Fatal(err)
		}
	}
	unusual := func() string {
		t.Helper()
		accounts, err := c.ListAccounts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range accounts {
			if a.Id == account.Id {
				return a.UnusualServer
			}
		}
		t.Fatalf("account %d not listed", account.Id)
		return ""
	}
	info := func(id client.AccountId) map[string]string {
		t.Helper()
		infos, err := c.AccountHostInfo(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if infos == nil {
			return nil
		}
		text := map[string]string{}
		for _, i := range infos {
			text[i.Label.String()] = i.Value.String()
		}
		return text
	}

	if got := unusual(); got != "" {
		t.Errorf("never seen: flagged as %q", got)
	}
	if got := info(account.Id); got != nil {
		t.Errorf("never seen: host info %v", got)
	}

	setCache(`{"authorized_keys_hash":"","last_seen":{"at":"2026-12-13T16:02:11Z","addr":"router.example:22","server_version":"SSH-2.0-dropbear_2025.89"}}`)
	if got := unusual(); got != "dropbear_2025.89" {
		t.Errorf("Dropbear: flagged as %q", got)
	}
	if got, err := c.GetAccount(ctx, account.Id); err != nil || got.UnusualServer != "dropbear_2025.89" {
		t.Errorf("GetAccount: flagged as %q (%v)", got.UnusualServer, err)
	}
	got := info(account.Id)
	if got["SSH server"] != "SSH-2.0-dropbear_2025.89" || got["Suggestion"] == "" {
		t.Errorf("Dropbear: host info %v, want the server and a suggestion for the key line", got)
	}

	setCache(`{"authorized_keys_hash":"","last_seen":{"at":"2026-12-13T16:02:11Z","addr":"router.example:22","server_version":"SSH-2.0-OpenSSH_10.0"}}`)
	if got := unusual(); got != "" {
		t.Errorf("OpenSSH: flagged as %q", got)
	}

	setCache("not json")
	if got := unusual(); got != "" {
		t.Errorf("broken cache: flagged as %q", got)
	}
	if got := info(account.Id); got != nil {
		t.Errorf("broken cache: host info %v", got)
	}

	if got := info(1); got != nil {
		t.Errorf("mock connector: host info %v", got)
	}
	if _, err := c.AccountHostInfo(ctx, 99); err == nil {
		t.Error("unknown account: no error")
	}
}

// Accounts are grouped by the server software of their last login, most
// accounts first; the unknown ones (never seen, broken cache, a connector
// that records nothing) come last.
func TestListServers(t *testing.T) {
	ctx := context.Background()
	c, _ := newSeededClient(t, 1, 0) // account 1 uses the mock connector
	seen := func(host, version string) client.AccountId {
		t.Helper()
		a, err := c.CreateAccount(ctx, "root", host, 22, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)})
		if err != nil {
			t.Fatal(err)
		}
		raw := "not json"
		if version != "" {
			raw = `{"authorized_keys_hash":"","last_seen":{"at":"2026-12-13T16:02:11Z","addr":"` + host + `:22","server_version":"` + version + `"}}`
		}
		if _, err := c.bun.ExecContext(ctx, "UPDATE accounts SET connector_cache = ? WHERE id = ?", raw, int(a.Id)); err != nil {
			t.Fatal(err)
		}
		return a.Id
	}
	router := seen("router.example", "SSH-2.0-dropbear_2025.89")
	web := seen("web.example", "SSH-2.0-OpenSSH_10.0p2 Debian-5")
	db := seen("db.example", "SSH-2.0-OpenSSH_10.0p2")
	old := seen("old.example", "SSH-2.0-OpenSSH_9.2p1")
	broken := seen("broken.example", "")

	got, err := c.ListServers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []client.Server{
		{"OpenSSH", "10.0p2", false, []client.AccountId{web, db}},
		{"Dropbear", "2025.89", true, []client.AccountId{router}},
		{"OpenSSH", "9.2p1", false, []client.AccountId{old}},
		{"", "", false, []client.AccountId{1, broken}},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("ListServers() =\n%v\nwant\n%v", got, want)
	}
}
