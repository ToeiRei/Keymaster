// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package testui

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"golang.org/x/crypto/ssh"
)

// NewKey returns a fresh ed25519 key as an authorized_keys line and as the
// PEM private key an ssh account takes.
func NewKey(t testing.TB) (authorized, private string) {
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

// MissingKey is the key id of the link LinkFixture adds to a key that does
// not exist.
const MissingKey client.PublicKeyId = 9999

// Fixture is what LinkFixture created, by name.
type Fixture struct {
	Accounts map[string]client.Account
	Keys     map[string]client.PublicKey
}

// fixtureNow is the time all LinkFixture expiries are relative to, so two
// fixtures have the same ones.
var fixtureNow = time.Now().Truncate(time.Second)

// LinkFixture creates every case the link counts tell apart, through the
// client interface, in the same order on any client: global keys alive,
// expiring and expired, keys without links, with live and with expired
// links, an expired key that is linked, global keys that are linked too, a
// deactivated account (off), an account without links (bare) and a link of
// a2 to MissingKey. The last one only exists where the client does not
// check the key.
func LinkFixture(t testing.TB, cl client.Client) Fixture {
	t.Helper()
	ctx := context.Background()
	past, future := fixtureNow.Add(-48*time.Hour), fixtureNow.Add(48*time.Hour)
	f := Fixture{map[string]client.Account{}, map[string]client.PublicKey{}}
	for _, name := range []string{"a1", "a2", "off", "bare"} {
		_, private := NewKey(t)
		a, err := cl.CreateAccount(ctx, "root", name+".example", 22, "", "ssh", map[string]string{"private_key": private})
		if err != nil {
			t.Fatal(err)
		}
		f.Accounts[name] = a
	}
	off, err := cl.SetAccountActive(ctx, f.Accounts["off"].Id, false)
	if err != nil {
		t.Fatal(err)
	}
	f.Accounts["off"] = off

	type link struct {
		account string
		expires time.Time
	}
	for _, s := range []struct {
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
		{"mixed links", false, future, []link{{"a1", time.Time{}}, {"a2", past}, {"off", past}}},
		{"expired key linked", false, past, []link{{"a2", time.Time{}}, {"off", future}}},
		{"global linked", true, time.Time{}, []link{{"a1", time.Time{}}, {"a2", past}}},
		{"global expired linked", true, past, []link{{"a1", past}, {"a2", future}, {"off", time.Time{}}}},
	} {
		authorized, _ := NewKey(t)
		k, err := cl.CreatePublicKey(ctx, authorized, s.name, "", s.global, s.expires)
		if err != nil {
			t.Fatal(err)
		}
		f.Keys[s.name] = k
		for _, l := range s.links {
			if _, err := cl.CreateLink(ctx, f.Accounts[l.account].Id, k.Id, l.expires); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := cl.CreateLink(ctx, f.Accounts["a2"].Id, MissingKey, time.Time{}); err != nil {
		t.Logf("no link to a missing key: %v", err)
	}
	return f
}

// Call is one call a Recorder saw: the method and its arguments by name.
type Call struct {
	Method string
	Args   map[string]any
}

// Recorder passes every call to its base and records it. WithTransaction is
// flattened: fn runs on the Recorder itself, so its calls are recorded, but
// nothing rolls back.
type Recorder struct {
	*mock.Client
	mu    sync.Mutex
	calls []Call
}

// *[Recorder] implements [client.Client]
var _ client.Client = (*Recorder)(nil)

// NewRecorder records the calls to base.
func NewRecorder(base client.Client) *Recorder {
	r := &Recorder{}
	r.Client = mock.NewClient(
		mock.WitchBaseClient(base),
		mock.WitchPre(func(method string, args map[string]any) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.calls = append(r.calls, Call{method, args})
			return nil
		}),
		mock.WitchOverwrites(mock.ClientOverwrites{
			WithTransaction: func(ctx context.Context, fn func(context.Context, client.Client) error) error { return fn(ctx, r) },
		}),
	)
	return r
}

// Take returns the calls so far and starts over.
func (r *Recorder) Take() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := r.calls
	r.calls = nil
	return calls
}

// Counts is the number of calls per method.
func Counts(calls []Call) map[string]int {
	counts := map[string]int{}
	for _, c := range calls {
		counts[c.Method]++
	}
	return counts
}

// LinkSets are the links of all SetLinksForAccount and SetLinksForPublicKey
// calls, in order: a map[client.PublicKeyId]time.Time or a
// map[client.AccountId]time.Time each.
func LinkSets(calls []Call) []any {
	var sets []any
	for _, c := range calls {
		switch c.Method {
		case "SetLinksForAccount":
			sets = append(sets, c.Args["keys"])
		case "SetLinksForPublicKey":
			sets = append(sets, c.Args["accounts"])
		}
	}
	return sets
}

// SameCounts reports whether calls are exactly want, counted per method.
func SameCounts(calls []Call, want map[string]int) bool { return maps.Equal(Counts(calls), want) }
