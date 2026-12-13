// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package linkpublickey

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite"
	"github.com/toeirei/keymaster/v2/client/mock"
	"golang.org/x/crypto/ssh"
)

func newKey(t *testing.T) (string, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))), string(pem.EncodeToMemory(block))
}

// fixture returns a key linked to three of four accounts, one link expired and
// one account deactivated.
func fixture(t *testing.T) (client.Client, client.PublicKey) {
	t.Helper()
	ctx := context.Background()
	c, err := bunrewrite.NewDefaultBunClient(log.New(io.Discard, "", 0), "test.tui.linkpublickey")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })

	pub, _ := newKey(t)
	publicKey, err := c.CreatePublicKey(ctx, pub, "key", "", false, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for i, expiresAt := range []time.Time{{}, time.Now().Add(-48 * time.Hour), time.Now().Add(48 * time.Hour), {}} {
		_, priv := newKey(t)
		account, err := c.CreateAccount(ctx, "root", "host"+string(rune('a'+i))+".example", 22, "", "ssh", map[string]string{"private_key": priv})
		if err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			if _, err := c.SetAccountActive(ctx, account.Id, false); err != nil {
				t.Fatal(err)
			}
		}
		if i == 3 {
			continue
		}
		if _, err := c.CreateLink(ctx, account.Id, publicKey.Id, expiresAt); err != nil {
			t.Fatal(err)
		}
	}
	return c, publicKey
}

// sameRecords compares the shown fields; the account's secret is a fresh value
// on every read, so the accounts themselves never compare equal.
func sameRecords(a, b []recordT) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.link != y.link || x.account.Id != y.account.Id || x.account.String() != y.account.String() ||
			x.account.IsActive != y.account.IsActive || x.account.Connector != y.account.Connector {
			return false
		}
	}
	return true
}

// TestListRecords compares the list with one account lookup per link, as it
// was read before, both with the batch call and with the fallback when it
// fails.
func TestListRecords(t *testing.T) {
	ctx := context.Background()
	base, publicKey := fixture(t)

	links, err := base.ListLinksForPublicKey(ctx, publicKey.Id, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 3 {
		t.Fatalf("fixture has %d links, want 3", len(links))
	}
	want := make([]recordT, len(links))
	for i, link := range links {
		if want[i], err = linkToRecord(ctx, base, link); err != nil {
			t.Fatal(err)
		}
	}

	for name, tc := range map[string]struct {
		overwrites mock.ClientOverwrites
		calls      map[string]int
	}{
		"batch": {mock.ClientOverwrites{}, map[string]int{"ListLinksForPublicKey": 1, "GetAccounts": 1, "GetAccount": 0}},
		"fallback": {mock.ClientOverwrites{
			GetAccounts: func(context.Context, ...client.AccountId) ([]client.Account, error) {
				return nil, errors.New("batch failed")
			},
		}, map[string]int{"ListLinksForPublicKey": 1, "GetAccount": 3}},
	} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			calls := map[string]int{}
			c := &mock.Client{BaseClient: base, Overwrites: tc.overwrites, Pre: func(method string, _ map[string]any) error {
				mu.Lock()
				defer mu.Unlock()
				calls[method]++
				return nil
			}}

			got, err := listRecords(ctx, c, publicKey)
			if err != nil {
				t.Fatal(err)
			}
			if !sameRecords(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			for method, n := range tc.calls {
				if calls[method] != n {
					t.Fatalf("got calls %v, want %v", calls, tc.calls)
				}
			}
		})
	}
}
