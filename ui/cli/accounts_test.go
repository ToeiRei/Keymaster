// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

func TestOpenClientAuditReferrer(t *testing.T) {
	previousConfig, previousReferrer := appConfig, auditReferrer
	t.Cleanup(func() {
		appConfig, auditReferrer = previousConfig, previousReferrer
	})
	for _, tc := range []struct {
		name, referrer, want string
	}{
		{name: "default", want: "keymaster cli"},
		{name: "explicit", referrer: "  automation  ", want: "automation"},
		{name: "limited", referrer: strings.Repeat("x", 256), want: strings.Repeat("x", 255)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := NewRootCmd()
			if err := root.PersistentFlags().Set("referrer", tc.referrer); err != nil {
				t.Fatal(err)
			}
			appConfig = config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: filepath.Join(t.TempDir(), "audit.db")}}
			c, err := openClient(root)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			defer func() {
				if err := c.Close(ctx); err != nil {
					t.Errorf("close client: %v", err)
				}
			}()
			alg, data := testKeyParts(t)
			if _, err := c.CreatePublicKey(ctx, alg+" "+data, "test", "", time.Time{}); err != nil {
				t.Fatal(err)
			}
			logs, err := c.ListAuditLogs(ctx, 0, 0)
			if err != nil || len(logs) == 0 {
				t.Fatalf("audit logs = %v, error = %v", logs, err)
			}
			if logs[0].Metadata.Referer != tc.want {
				t.Fatalf("audit referrer = %q, want %q", logs[0].Metadata.Referer, tc.want)
			}
		})
	}
}

func testSecret(t *testing.T) map[string]string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	return map[string]string{"private_key": string(pem.EncodeToMemory(block))}
}

func TestAccountCommands_Flow(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(t)
	var out bytes.Buffer

	if err := createAccount(ctx, c, &out, "testuser", "10.0.0.5", 22, "mail server", "ssh", testSecret(t)); err != nil {
		t.Fatalf("createAccount: %v", err)
	}
	accs, err := c.ListAccounts(ctx)
	if err != nil || len(accs) != 1 {
		t.Fatalf("ListAccounts: %v err=%v", accs, err)
	}
	id := accs[0].Id

	out.Reset()
	if err := listAccounts(ctx, c, &out, "", "MAIL"); err != nil || !strings.Contains(out.String(), "10.0.0.5") {
		t.Fatalf("list by description: %q err=%v", out.String(), err)
	}

	out.Reset()
	if err := showAccount(ctx, c, &out, "testuser@10.0.0.5"); err != nil || !strings.Contains(out.String(), "mail server") {
		t.Fatalf("show by user@host: %q err=%v", out.String(), err)
	}

	// updating a field must keep the stored secret
	out.Reset()
	desc, port := "mail server (old)", 2222
	if err := updateAccount(ctx, c, &out, id, accountChanges{Description: &desc, Port: &port}); err != nil {
		t.Fatalf("updateAccount: %v", err)
	}
	got, err := c.GetAccount(ctx, id)
	if err != nil || got.Description != desc || got.Port != 2222 || got.ConnectorSecret == nil {
		t.Fatalf("after update: %+v err=%v", got, err)
	}

	// an empty value clears the stored one; the key needs no passphrase
	secret := testSecret(t)
	secret["passphrase"] = ""
	if err := updateAccount(ctx, c, &out, id, accountChanges{Secret: secret}); err != nil {
		t.Fatalf("update the secret: %v", err)
	}

	out.Reset()
	if err := updateAccount(ctx, c, &out, id, accountChanges{}); err != nil || !strings.Contains(out.String(), "No fields to update") {
		t.Fatalf("empty update: %q err=%v", out.String(), err)
	}

	for _, active := range []bool{false, true} {
		out.Reset()
		if err := setAccountActive(ctx, c, &out, id, active); err != nil {
			t.Fatalf("setAccountActive(%v): %v", active, err)
		}
		if got, _ := c.GetAccount(ctx, id); got.IsActive != active {
			t.Fatalf("IsActive = %v, want %v", got.IsActive, active)
		}
	}

	out.Reset()
	if err := listAccounts(ctx, c, &out, "bogus", ""); err == nil {
		t.Fatalf("expected error for invalid status filter")
	}
}

// The list flags a server other than OpenSSH in its last column; show prints
// what the connector knows about the host.
func TestAccountCommands_ShowTheServer(t *testing.T) {
	ctx := context.Background()
	router := client.Account{Id: 7, Username: "root", Host: "router.lan", Port: 22, Connector: "ssh", IsActive: true, UnusualServer: "dropbear_2025.89"}
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts:      func(context.Context) ([]client.Account, error) { return []client.Account{router}, nil },
		GetAccount:        func(context.Context, client.AccountId) (client.Account, error) { return router, nil },
		ListAccountAccess: func(context.Context, client.AccountId) ([]client.Access, error) { return nil, nil },
		AccountHostInfo: func(context.Context, client.AccountId) ([]client.HostInfo, error) {
			return []client.HostInfo{{Label: i18n.RawText("SSH server"), Value: i18n.RawText("SSH-2.0-dropbear_2025.89")}}, nil
		},
	}))
	var out bytes.Buffer
	if err := listAccounts(ctx, c, &out, "", ""); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], "SERVER") || !strings.HasSuffix(lines[1], "dropbear_2025.89") {
		t.Fatalf("list:\n%s", out.String())
	}
	out.Reset()
	if err := showAccount(ctx, c, &out, "7"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "\nHost:\nSSH server:  SSH-2.0-dropbear_2025.89\n") {
		t.Fatalf("show:\n%s", out.String())
	}
}

func TestAccountServers(t *testing.T) {
	ctx := context.Background()
	servers := []client.Server{
		{"OpenSSH", "10.0p2", false, []client.AccountId{2, 5}},
		{"Dropbear", "2025.89", true, []client.AccountId{7}},
		{"", "", false, []client.AccountId{9}},
	}
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListServers: func(context.Context) ([]client.Server, error) { return servers, nil },
	}))
	var out bytes.Buffer
	if err := listServers(ctx, c, &out); err != nil {
		t.Fatal(err)
	}
	want := "SERVER    VERSION  ACCOUNTS  IDS\n" +
		"OpenSSH   10.0p2   2         2,5\n" +
		"Dropbear  2025.89  1         7\n" +
		"unknown            1         9\n"
	if out.String() != want {
		t.Fatalf("servers:\n%s\nwant\n%s", out.String(), want)
	}

	servers = nil
	out.Reset()
	if err := listServers(ctx, c, &out); err != nil || out.String() != "No accounts found.\n" {
		t.Fatalf("no accounts: %q (%v)", out.String(), err)
	}
}

func TestListHealth(t *testing.T) {
	ctx := context.Background()
	health := []client.AccountHealth{
		{Account: 2, Findings: []client.Finding{{"weak_key_line", "plain"}}},
		{Account: 5},
		{Account: 7, Findings: []client.Finding{{"failing", "timeout"}, {"unusual_server", "dropbear_2025.89"}}},
	}
	c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccountHealth: func(context.Context) ([]client.AccountHealth, error) { return health, nil },
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Id: 2, Username: "root", Host: "web", Port: 22}, {Id: 7, Username: "admin", Host: "router", Port: 22}}, nil
		},
	}))
	var out bytes.Buffer
	if err := listHealth(ctx, c, &out); err != nil {
		t.Fatal(err)
	}
	want := "ID  ACCOUNT       FINDING         DETAIL\n" +
		"7   admin@router  failing         timeout\n" +
		"2   root@web      weak_key_line   plain\n" +
		"7   admin@router  unusual_server  dropbear_2025.89\n"
	if out.String() != want {
		t.Fatalf("health:\n%s\nwant\n%s", out.String(), want)
	}

	health = health[1:2]
	out.Reset()
	if err := listHealth(ctx, c, &out); err != nil || out.String() != "No findings.\n" {
		t.Fatalf("no findings: %q (%v)", out.String(), err)
	}
}

func TestAssignAndUnassignKey(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(t)
	acc, err := c.CreateAccount(ctx, "root", "example.com", 22, "", "ssh", testSecret(t))
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	alg, data := testKeyParts(t)
	key, err := c.CreatePublicKey(ctx, alg+" "+data, "k@example.com", "", time.Time{})
	if err != nil {
		t.Fatalf("CreatePublicKey: %v", err)
	}

	steps := []struct {
		unassign bool
		want     string
	}{
		{false, "assigned to account"},
		{false, "already assigned"},
		{true, "unassigned from account"},
	}
	for _, s := range steps {
		var out bytes.Buffer
		if s.unassign {
			err = unassignKey(ctx, c, &out, acc.Id, key.Id)
		} else {
			err = assignKey(ctx, c, &out, acc.Id, key.Id)
		}
		if err != nil || !strings.Contains(out.String(), s.want) {
			t.Fatalf("unassign=%v: %q err=%v, want %q", s.unassign, out.String(), err, s.want)
		}
	}

	if rules, err := c.ListRules(ctx, true); err != nil || len(rules) != 0 {
		t.Fatalf("unassign must delete the rule: %+v, %v", rules, err)
	}
	if err := unassignKey(ctx, c, &bytes.Buffer{}, acc.Id, key.Id); err == nil {
		t.Fatalf("unassigning a missing assignment should fail")
	}
	if err := assignKey(ctx, c, &bytes.Buffer{}, acc.Id, client.PublicKeyId(999)); err == nil {
		t.Fatalf("assigning an unknown key should fail")
	}
}

func TestFindAccount_Ambiguous(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(t)
	for _, user := range []string{"alice", "bob"} {
		if _, err := c.CreateAccount(ctx, user, "shared.example", 22, "", "ssh", testSecret(t)); err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
	}
	if _, err := findAccount(ctx, c, "shared.example"); err == nil {
		t.Fatalf("expected ambiguity error")
	}
	if acc, err := findAccount(ctx, c, "bob@shared.example"); err != nil || acc.Username != "bob" {
		t.Fatalf("user@host lookup: %+v err=%v", acc, err)
	}
}

func TestFindAccount_TwoPorts(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(t)
	for _, port := range []int{22, 2222} {
		if _, err := c.CreateAccount(ctx, "git", "forge.example", port, "", "ssh", testSecret(t)); err != nil {
			t.Fatalf("CreateAccount port %d: %v", port, err)
		}
	}
	if _, err := findAccount(ctx, c, "git@forge.example"); err == nil || !strings.Contains(err.Error(), "user@host:port") {
		t.Fatalf("git@forge.example: %v, want an ambiguity error naming user@host:port", err)
	}
	for identifier, port := range map[string]int{"git@forge.example:22": 22, "git@forge.example:2222": 2222} {
		if acc, err := findAccount(ctx, c, identifier); err != nil || acc.Port != port {
			t.Fatalf("findAccount(%q) = %+v, %v; want port %d", identifier, acc, err, port)
		}
	}
}

func TestFindAccount_Identifiers(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(t)
	want, err := c.CreateAccount(ctx, "alice", "example.com", 22, "web server", "ssh", testSecret(t))
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	for _, identifier := range []string{strconv.Itoa(int(want.Id)), "EXAMPLE.COM", "Alice@Example.Com"} {
		t.Run(identifier, func(t *testing.T) {
			got, err := findAccount(ctx, c, identifier)
			if err != nil || got.Id != want.Id {
				t.Fatalf("findAccount(%q) = %+v, %v; want ID %d", identifier, got, err, want.Id)
			}
		})
	}
	for _, identifier := range []string{"", "999999", "missing.example"} {
		t.Run(identifier, func(t *testing.T) {
			if _, err := findAccount(ctx, c, identifier); err == nil {
				t.Fatalf("findAccount(%q) succeeded for a missing account", identifier)
			}
		})
	}
}

func TestWithClientReleasesLockWhenCancelled(t *testing.T) {
	previousConfig := appConfig
	t.Cleanup(func() { appConfig = previousConfig })
	appConfig = config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: filepath.Join(t.TempDir(), "lock.db")}}
	root := NewRootCmd()
	ctx, cancel := context.WithCancel(context.Background())
	root.SetContext(ctx)
	if err := withClient(root, func(client.Client) error {
		cancel()
		return nil
	}); err != nil {
		t.Fatalf("withClient: %v", err)
	}
	c, err := openClient(root)
	if err != nil {
		t.Fatalf("reopen after a cancelled command: %v", err)
	}
	if err := c.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTerminalRequesterEndsWithContext(t *testing.T) {
	in, _ := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	requester := newTerminalRequester(ctx, in, io.Discard)
	time.AfterFunc(50*time.Millisecond, cancel)
	answer := make(chan string, 1)
	go func() { answer <- requester.RequestText(stringer("name")) }()
	select {
	case got := <-answer:
		if got != "" {
			t.Fatalf("answer = %q, want empty", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("prompt did not end with its context")
	}
	if got := requester.RequestChoice(stringer("trust?"), []fmt.Stringer{stringer("yes")}); got != -1 {
		t.Fatalf("choice after the context ended = %d, want -1", got)
	}
}

type stringer string

func (s stringer) String() string { return string(s) }
