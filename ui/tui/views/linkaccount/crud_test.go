// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package linkaccount

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"slices"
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

// fixture returns an account linked to three of four keys, one link expired.
func fixture(t *testing.T) (client.Client, client.Account) {
	t.Helper()
	ctx := context.Background()
	c, err := bunrewrite.NewDefaultBunClient(log.New(io.Discard, "", 0), "test.tui.linkaccount")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })

	_, priv := newKey(t)
	account, err := c.CreateAccount(ctx, "root", "host.example", 22, "", "ssh", map[string]string{"private_key": priv})
	if err != nil {
		t.Fatal(err)
	}
	for i, expiresAt := range []time.Time{{}, time.Now().Add(-48 * time.Hour), time.Now().Add(48 * time.Hour), {}} {
		pub, _ := newKey(t)
		publicKey, err := c.CreatePublicKey(ctx, pub, "key"+string(rune('a'+i)), "", false, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if i == 3 {
			continue
		}
		if _, err := c.CreateLink(ctx, account.Id, publicKey.Id, expiresAt); err != nil {
			t.Fatal(err)
		}
	}
	return c, account
}

// TestListRecords compares the list with one key lookup per link, as it was
// read before, both with the batch call and with the fallback when it fails.
func TestListRecords(t *testing.T) {
	ctx := context.Background()
	base, account := fixture(t)

	links, err := base.ListLinksForAccount(ctx, account.Id, true)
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
		"batch": {mock.ClientOverwrites{}, map[string]int{"ListLinksForAccount": 1, "GetPublicKeys": 1, "GetPublicKey": 0}},
		"fallback": {mock.ClientOverwrites{
			GetPublicKeys: func(context.Context, ...client.PublicKeyId) ([]client.PublicKey, error) {
				return nil, errors.New("batch failed")
			},
		}, map[string]int{"ListLinksForAccount": 1, "GetPublicKey": 3}},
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

			got, err := listRecords(ctx, c, account)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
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
