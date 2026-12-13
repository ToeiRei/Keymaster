// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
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

// fixture covers every case the counts distinguish: global keys alive, expired
// and expiring later, keys without links, with alive and expired links, an
// expired key that is still linked, global keys that are also linked, and a
// deactivated account.
func fixture(t *testing.T) client.Client {
	t.Helper()
	ctx := context.Background()
	c, err := bunrewrite.NewDefaultBunClient(log.New(io.Discard, "", 0), "test.tui.publickey")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(ctx) })

	past, future := time.Now().Add(-48*time.Hour), time.Now().Add(48*time.Hour)

	accounts := make([]client.Account, 3)
	for i := range accounts {
		_, priv := newKey(t)
		accounts[i], err = c.CreateAccount(ctx, "root", "host"+string(rune('a'+i))+".example", 22, "", "ssh", map[string]string{"private_key": priv})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.SetAccountActive(ctx, accounts[2].Id, false); err != nil {
		t.Fatal(err)
	}

	type link struct {
		account   int
		expiresAt time.Time
	}
	for _, k := range []struct {
		comment   string
		global    bool
		expiresAt time.Time
		links     []link
	}{
		{"global alive", true, time.Time{}, nil},
		{"global expired", true, past, nil},
		{"global expires later", true, future, nil},
		{"no links", false, time.Time{}, nil},
		{"alive links", false, time.Time{}, []link{{0, time.Time{}}, {2, future}}},
		{"expired link", false, time.Time{}, []link{{0, past}}},
		{"expired key linked", false, past, []link{{1, time.Time{}}}},
		{"global linked", true, time.Time{}, []link{{0, past}, {1, time.Time{}}}},
		{"global expired linked", true, past, []link{{0, time.Time{}}, {1, past}}},
		{"mixed links", false, future, []link{{0, time.Time{}}, {1, past}, {2, past}}},
	} {
		pub, _ := newKey(t)
		publicKey, err := c.CreatePublicKey(ctx, pub, k.comment, "", k.global, k.expiresAt)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range k.links {
			if _, err := c.CreateLink(ctx, accounts[l.account].Id, publicKey.Id, l.expiresAt); err != nil {
				t.Fatal(err)
			}
		}
	}
	return c
}

// countingClient forwards to base and counts the calls per method.
func countingClient(base client.Client) (*mock.Client, func() map[string]int) {
	var mu sync.Mutex
	calls := map[string]int{}
	c := &mock.Client{BaseClient: base, Pre: func(method string, _ map[string]any) error {
		mu.Lock()
		defer mu.Unlock()
		calls[method]++
		return nil
	}}
	return c, func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		return calls
	}
}

// TestRecordCountsMatchClient compares the counts with what the client calls
// they replace return.
func TestRecordCountsMatchClient(t *testing.T) {
	ctx := context.Background()
	c := fixture(t)

	records, err := listRecords(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 10 {
		t.Fatalf("got %d records, want 10", len(records))
	}

	count := func(n int, err error) int {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, record := range records {
		id := record.publicKey.Id
		activeLinks, err := c.ListLinksForPublicKey(ctx, id, false)
		allLinks, err2 := c.ListLinksForPublicKey(ctx, id, true)
		activeAccounts, err3 := c.ListAccountsLinkedToPublicKey(ctx, id, false)
		allAccounts, err4 := c.ListAccountsLinkedToPublicKey(ctx, id, true)
		want := recordT{
			record.publicKey,
			count(len(activeLinks), err),
			count(len(activeAccounts), err3),
			count(len(allLinks), err2),
			count(len(allAccounts), err4),
		}
		if record != want {
			t.Errorf("%q: got %+v, want %+v", record.publicKey.Comment, record, want)
		}

		single, err := loadRecord(ctx, c, record.publicKey)
		if err != nil {
			t.Fatal(err)
		}
		if single != want {
			t.Errorf("%q single: got %+v, want %+v", record.publicKey.Comment, single, want)
		}
	}
}

// TestListRecordsQueries makes sure listing reads the accounts once and the
// links once per key, instead of four link and account calls per key.
func TestListRecordsQueries(t *testing.T) {
	c, calls := countingClient(fixture(t))
	if _, err := listRecords(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListPublicKeys": 1, "ListAccounts": 1, "ListLinksForPublicKey": 10}
	got := calls()
	if len(got) != len(want) {
		t.Fatalf("got calls %v, want %v", got, want)
	}
	for method, n := range want {
		if got[method] != n {
			t.Fatalf("got calls %v, want %v", got, want)
		}
	}
}
