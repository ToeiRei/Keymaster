// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
)

// The last login's server reaches lists and details; broken or empty caches
// describe nothing.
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
	info := func(id api.AccountId) map[string]string {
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

// Accounts are grouped by server, most accounts first, unknown last.
func TestListServers(t *testing.T) {
	ctx := context.Background()
	c, _ := newSeededClient(t, 1, 0) // account 1 uses the mock connector
	seen := func(host, version string) api.AccountId {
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
	want := []api.Server{
		{"OpenSSH", "10.0p2", false, []api.AccountId{web, db}},
		{"Dropbear", "2025.89", true, []api.AccountId{router}},
		{"OpenSSH", "9.2p1", false, []api.AccountId{old}},
		{"", "", false, []api.AccountId{1, broken}},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("ListServers() =\n%v\nwant\n%v", got, want)
	}
}

// Health joins the stored contacts, the cache and the secret; inactive
// accounts have no findings.
func TestListAccountHealth(t *testing.T) {
	ctx := context.Background()
	c, _ := newSeededClient(t, 1, 0) // account 1 uses the mock connector
	add := func(host, set string, args ...any) api.AccountId {
		t.Helper()
		a, err := c.CreateAccount(ctx, "root", host, 22, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)})
		if err != nil {
			t.Fatal(err)
		}
		if set != "" {
			if _, err := c.bun.ExecContext(ctx, "UPDATE accounts SET "+set+" WHERE id = ?", append(args, int(a.Id))...); err != nil {
				t.Fatal(err)
			}
		}
		return a.Id
	}
	recent := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	cache := func(at time.Time, version, authKeyType string) string {
		return `{"authorized_keys_hash":"","last_seen":{"at":"` + at.Format(time.RFC3339) + `","addr":"h:22","server_version":"` + version + `","auth_key_type":"` + authKeyType + `"}}`
	}
	web := add("web.example", "connector_cache = ?", cache(recent, "SSH-2.0-OpenSSH_10.0p2", "ed25519"))
	router := add("router.example", "connector_cache = ?", cache(recent, "SSH-2.0-dropbear_2025.89", ""))
	old := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	gone := add("gone.example", "connector_cache = ?, contact_failures = 4, last_failure_category = 'timeout'", cache(old, "SSH-2.0-OpenSSH_9.2p1", "ed25519"))
	rotating := add("rotating.example", "last_contact_at = ?, connector_secret_rollback = 'x'", recent)
	off := add("off.example", "is_active = ?", false)

	unusual := func(id api.AccountId) bool {
		t.Helper()
		all, err := c.ListAccountHealth(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return all[slices.IndexFunc(all, func(h api.AccountHealth) bool { return h.Account == id })].Unusual
	}
	if unusual(web) || !unusual(router) {
		t.Errorf("OpenSSH is unusual: %t, Dropbear: %t", unusual(web), unusual(router))
	}
	health, err := c.ListAccountHealth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byId := map[api.AccountId]api.AccountHealth{}
	for _, h := range health {
		byId[h.Account] = h
	}
	codes := func(id api.AccountId) []string {
		var out []string
		for _, f := range byId[id].Findings {
			out = append(out, f.Code+":"+f.Detail)
		}
		return out
	}
	if len(health) != 6 || health[0].Account != 1 {
		t.Fatalf("ListAccountHealth() = %v, want 6 accounts sorted by id", health)
	}
	if h := byId[web]; h.Server != "OpenSSH" || h.Version != "10.0p2" || h.SystemKeyType != "ed25519" || !h.LastContact.Equal(recent) || h.Findings != nil {
		t.Errorf("web: %+v", h)
	}
	if got, want := codes(router), []string{"foreign_login:", "untested:dropbear_2025.89", "unusual_server:dropbear_2025.89"}; !slices.Equal(got, want) {
		t.Errorf("router: %v, want %v", got, want)
	}
	if got, want := codes(gone), []string{"failing:timeout", "stale:2025-01-02"}; !slices.Equal(got, want) {
		t.Errorf("gone: %v, want %v", got, want)
	}
	if got, want := codes(rotating), []string{"rotation_pending:"}; !slices.Equal(got, want) {
		t.Errorf("rotating: %v, want %v", got, want)
	}
	if got := codes(off); got != nil {
		t.Errorf("inactive: %v", got)
	}
	if got, want := codes(1), []string{"never_reached:"}; !slices.Equal(got, want) {
		t.Errorf("mock account: %v, want %v", got, want)
	}
}
