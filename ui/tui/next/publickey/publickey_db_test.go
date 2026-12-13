// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package publickey

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"log"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite"
	"github.com/toeirei/keymaster/v2/client/mock"
	"golang.org/x/crypto/ssh"
)

// The tests here run against the real client on SQLite in memory: the
// counts the list computes must equal what the client's queries return.

func newKey(t *testing.T) (authorized, private string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))), string(pem.EncodeToMemory(block))
}

// dbFixture has every case for the counts: global keys alive and expired,
// keys without, with live and with expired links, an expired key that is
// linked, global keys that are linked too, and a deactivated account.
func dbFixture(t *testing.T) (*bunrewrite.Client, map[string]client.PublicKey) {
	t.Helper()
	ctx := context.Background()
	cl, err := bunrewrite.NewDefaultBunClient(log.Default(), "test.tui.next.publickey")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cl.Close(ctx) })
	past, future := time.Now().Add(-48*time.Hour), time.Now().Add(48*time.Hour)
	accounts := map[string]client.Account{}
	for _, name := range []string{"a1", "a2", "off"} {
		_, private := newKey(t)
		a, err := cl.CreateAccount(ctx, "root", name+".example", 22, "", "ssh", map[string]string{"private_key": private})
		if err != nil {
			t.Fatal(err)
		}
		accounts[name] = a
	}
	if _, err := cl.SetAccountActive(ctx, accounts["off"].Id, false); err != nil {
		t.Fatal(err)
	}
	type link struct {
		account string
		expires time.Time
	}
	specs := []struct {
		name    string
		global  bool
		expires time.Time
		links   []link
	}{
		{"global live", true, time.Time{}, nil},
		{"global expiring", true, future, nil},
		{"global expired", true, past, nil},
		{"no links", false, time.Time{}, nil},
		{"live links", false, time.Time{}, []link{{"a1", time.Time{}}, {"a2", future}}},
		{"expired link", false, time.Time{}, []link{{"a1", past}}},
		{"mixed links", false, future, []link{{"a1", time.Time{}}, {"off", past}}},
		{"expired key linked", false, past, []link{{"a2", time.Time{}}, {"off", future}}},
		{"global linked", true, time.Time{}, []link{{"a1", time.Time{}}, {"a2", past}}},
		{"global expired linked", true, past, []link{{"a1", past}, {"a2", future}, {"off", time.Time{}}}},
	}
	keys := map[string]client.PublicKey{}
	for _, s := range specs {
		authorized, _ := newKey(t)
		k, err := cl.CreatePublicKey(ctx, authorized, s.name, "", s.global, s.expires)
		if err != nil {
			t.Fatal(err)
		}
		keys[s.name] = k
		for _, l := range s.links {
			if _, err := cl.CreateLink(ctx, accounts[l.account].Id, k.Id, l.expires); err != nil {
				t.Fatal(err)
			}
		}
	}
	return cl, keys
}

// counting is a client that counts the calls, all inside one transaction
// included, and passes them to base.
type counting struct {
	*mock.Client
	mu    sync.Mutex
	calls map[string]int
}

func countCalls(base client.Client) *counting {
	c := &counting{calls: map[string]int{}}
	c.Client = mock.NewClient(
		mock.WitchBaseClient(base),
		mock.WitchPre(func(method string, _ map[string]any) error {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.calls[method]++
			return nil
		}),
		mock.WitchOverwrites(mock.ClientOverwrites{
			WithTransaction: func(ctx context.Context, fn func(context.Context, client.Client) error) error { return fn(ctx, c) },
		}),
	)
	return c
}

func (c *counting) take() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	calls := c.calls
	c.calls = map[string]int{}
	return calls
}

func TestCountsMatchClient(t *testing.T) {
	ctx := context.Background()
	cl, keys := dbFixture(t)
	k := &store{cl: cl}
	rs, err := k.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != len(keys) {
		t.Fatalf("%d records, want %d", len(rs), len(keys))
	}
	check := func(what string, r record) {
		t.Helper()
		active, err := cl.ListAccountsLinkedToPublicKey(ctx, r.key.Id, false)
		if err != nil {
			t.Fatal(err)
		}
		all, err := cl.ListAccountsLinkedToPublicKey(ctx, r.key.Id, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.activeAccounts != len(active) || r.totalAccounts != len(all) {
			t.Errorf("%s %q: %d/%d, client %d/%d", what, r.key.Comment, r.activeAccounts, r.totalAccounts, len(active), len(all))
		}
	}
	for _, r := range rs {
		check("list", r)
	}
	// saving builds the record without reading back; unchanged it must
	// count the same
	for _, r := range rs {
		saved, err := k.update(ctx, r.key.Id, toUpdate(r))
		if err != nil {
			t.Fatal(err)
		}
		check("update", saved)
		if len(saved.links) != len(r.links) {
			t.Errorf("update %q: %d chips, list %d", r.key.Comment, len(saved.links), len(r.links))
		}
	}
}

// TestQueries pins the calls: the list reads the links once per key, saving
// reads only the old links it syncs.
func TestQueries(t *testing.T) {
	ctx := context.Background()
	cl, keys := dbFixture(t)
	c := countCalls(cl)
	k := &store{cl: c}
	rs, err := k.list(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"ListAccounts": 1, "ListPublicKeys": 1, "ListLinksForPublicKey": len(keys)}
	if got := c.take(); !maps.Equal(got, want) {
		t.Fatalf("list calls %v, want %v", got, want)
	}
	var r record
	for _, x := range rs {
		if x.key.Id == keys["live links"].Id {
			r = x
		}
	}
	d := toUpdate(r)
	d.Accounts = d.Accounts[:1] // drop a link
	if _, err := k.update(ctx, r.key.Id, d); err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"WithTransaction": 1, "UpdatePublicKey": 1, "ListLinksForPublicKey": 1, "ChangeLinks": 1}
	if got := c.take(); !maps.Equal(got, want) {
		t.Fatalf("update calls %v, want %v", got, want)
	}
	authorized, _ := newKey(t)
	ak, err := parseKey(authorized + " new@host")
	if err != nil {
		t.Fatal(err)
	}
	created, err := k.create(ctx, createData{ak, "", "", false, time.Time{}, d.Accounts})
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"WithTransaction": 1, "CreatePublicKey": 1, "ChangeLinks": 1}
	if got := c.take(); !maps.Equal(got, want) {
		t.Fatalf("create calls %v, want %v", got, want)
	}
	if created.key.Id == 0 || created.key.Comment != "new@host" || len(created.links) != 1 || fmt.Sprint(created.activeAccounts, created.totalAccounts) != "1 1" {
		t.Fatalf("created record %+v", created)
	}
}
