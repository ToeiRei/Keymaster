// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that no deploy or reread gets in the way while unknown keys
// are being stored.

package deploy

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// slowKeys stores a public key only once it is let to.
type slowKeys struct {
	*testui.Client
	begun, on chan struct{}
	let       func()
}

func (c *slowKeys) CreatePublicKey(ctx context.Context, key, comment, info string, expiresAt time.Time) (client.PublicKey, error) {
	close(c.begun)
	<-c.on
	return c.Client.CreatePublicKey(ctx, key, comment, info, expiresAt)
}

// keeping is a deploy to two accounts, the second left out, with an unknown
// key on the first that is just being stored.
func keeping(t *testing.T) (f *flow, w *gg.Window, cl *slowKeys, a1, a2 client.Account) {
	t.Helper()
	cl = &slowKeys{Client: newClient(), begun: make(chan struct{}), on: make(chan struct{})}
	cl.let = sync.OnceFunc(func() { close(cl.on) })
	fx := testui.AccessFixture(t, cl.Client)
	a1, a2 = fx.Accounts["a1"], fx.Accounts["a2"]
	stranger, _ := testui.NewKey(t)
	cl.ChangeHost(a1, stranger+" stranger")
	w = covered(t)
	// a test that fails must not wait for the key for ever
	t.Cleanup(cl.let)
	Run(w, Deploy, cl, []client.Account{a1, a2}, nil)
	f = flowOf(t, w)
	arrive(t, w, f, reviewing)
	press(t, w, CheckID(a2.Id))
	press(t, w, KeepID)
	w.TestRender(nil)
	kittest.Click(t, w, KeepKeyID(0))
	w.TestRender(nil)
	kittest.Click(t, w, KeepAddID)
	<-cl.begun
	// the dialog is on its way out
	kittest.Pump(t, w, func() bool { return !kittest.Shown(w, KeepAddID) })
	return f, w, cl, a1, a2
}

// A deploy would remove the very keys that are being stored, so it waits until
// they are and the hosts were compared again.
func TestNoDeployWhileKeysAreKept(t *testing.T) {
	f, w, cl, a1, a2 := keeping(t)
	if err := w.TestClick(kittest.ID(t, w, NextID)); !errors.Is(err, gg.ErrTestDisabled) {
		t.Errorf("can deploy while keys are stored: %v", err)
	}
	f.next(w)
	if f.step != reviewing {
		t.Fatalf("step %v while keys are stored", f.step)
	}
	cl.let()
	kittest.Pump(t, w, func() bool { return f.step == reviewing && !f.again && len(f.unknownKeys()) == 0 })
	// what the user left out stays out
	if s := f.selected(); len(s) != 1 || s[0].Id != a1.Id || !f.skipped[a2.Id] {
		t.Fatalf("selected %v", s)
	}
	w.TestRender(nil)
	press(t, w, NextID)
	arrive(t, w, f, finished)
	if f.deployed[a2.Id] {
		t.Fatal("wrote to an account that was left out")
	}
}

// A flow that was left does not read the hosts once more.
func TestLeavingWhileKeysAreKept(t *testing.T) {
	f, w, cl, _, _ := keeping(t)
	f.close(w)
	runs := f.run
	cl.let()
	kit.Wait()
	w.FrameFn()
	w.FrameFn()
	if f.run != runs || f.again {
		t.Fatal("a flow that was left reads the hosts")
	}
}

// Hosts read while the keys were being stored do not know them yet.
func TestReadingWhileKeysAreKept(t *testing.T) {
	f, w, cl, a1, _ := keeping(t)
	f.back(w)
	f.compare(w, []client.Account{a1})
	arrive(t, w, f, reviewing)
	if len(f.unknownKeys()) != 1 {
		t.Fatal("the key is known already")
	}
	cl.let()
	kittest.Pump(t, w, func() bool { return !f.again && len(f.unknownKeys()) == 0 })
}

// A rule that is over already would let the next deploy remove what was to be
// kept, so there is none, and one is told.
func TestAKeyWhoseTimeMayBeUpIsNotKeptInSilence(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	a1, a2 := fx.Accounts["a1"], fx.Accounts["a2"]
	line, _ := testui.NewKey(t)
	parts := strings.Fields(line)
	now := time.Now()
	differs := func(at time.Time, options string) client.Difference {
		return client.Difference{Keys: []client.KeyDifference{{Change: client.Removed, Reason: client.ReasonUnknown,
			Algorithm: parts[0], Data: parts[1], Comment: "guest", HostExpiresAt: at, HostOptions: options}}}
	}
	local := `expiry-time="20300101",no-pty`
	f := newFlow(Deploy, cl, []client.Account{a1, a2}, nil)
	f.read = []client.Account{a1, a2}

	// over on one host, not yet on the other
	f.differences = map[client.AccountId]client.Difference{a1.Id: differs(now.Add(-8*time.Hour), local), a2.Id: differs(now.Add(5*time.Hour), "")}
	keys := f.unknownKeys()
	if len(keys) != 1 || !keys[0].restricted {
		t.Fatalf("got %+v", keys)
	}
	if lost := keys[0].lost(now, nil); !strings.Contains(lost, names([]client.Account{a1})) || !strings.Contains(lost, "May be over") {
		t.Errorf("says %q", lost)
	}
	if err := adopt(t.Context(), cl, keys); err != nil {
		t.Fatal(err)
	}
	pks, _ := cl.ListPublicKeys(t.Context())
	id := pks[slices.IndexFunc(pks, func(k client.PublicKey) bool { return k.Data == parts[1] })].Id
	rules, _ := cl.ListRules(t.Context(), true)
	var on []client.AccountId
	for _, r := range rules {
		if r.PublicKeyId == id {
			on = append(on, r.AccountId)
			if !r.ExpiresAt.Equal(now.Add(5 * time.Hour)) {
				t.Errorf("until %v", r.ExpiresAt)
			}
		}
	}
	if !slices.Equal(on, []client.AccountId{a2.Id}) {
		t.Errorf("rules for %v", on)
	}

	// over everywhere: nothing to tick
	f.differences = map[client.AccountId]client.Difference{a1.Id: differs(now.Add(-8*time.Hour), `expiry-time="20300101"`)}
	keys = f.unknownKeys()
	if keys[0].restricted {
		t.Error("an end is no restriction")
	}
	w := covered(t)
	f.keep(w, keys)
	w.TestRender(nil)
	if kittest.Shown(w, KeepKeyID(0)) || !strings.Contains(kittest.Texts(w), "time zone") {
		t.Errorf("offers to keep it:\n%s", kittest.Texts(w))
	}
}

// A rule for all keys takes a key that is added further than the accounts it
// was on.
func TestKeepingAKeyTellsWhereElseItGets(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	bare, a1 := fx.Accounts["bare"], fx.Accounts["a1"]
	line, _ := testui.NewKey(t)
	parts := strings.Fields(line)
	f := newFlow(Verify, cl, []client.Account{bare}, nil)
	f.read = []client.Account{bare}
	f.differences = map[client.AccountId]client.Difference{bare.Id: {Keys: []client.KeyDifference{
		{Change: client.Removed, Reason: client.ReasonUnknown, Algorithm: parts[0], Data: parts[1], Comment: "guest"},
		{Change: client.Removed, Reason: client.ReasonMarked, Algorithm: parts[0], Data: "x", Comment: "keymaster-rotating"},
	}}}
	keys := f.unknownKeys()
	if len(keys) != 1 {
		t.Fatalf("offers %+v", keys)
	}
	now := time.Now()
	f.data = data{accounts: []client.Account{bare, a1, fx.Accounts["off"]}}
	for name, c := range map[string]struct {
		rule client.Rule
		want []client.Account
	}{
		"all accounts":     {client.Rule{}, []client.Account{a1}},
		"one by its tag":   {client.Rule{AccountTag: "site:berlin", ExpiresAt: now.Add(time.Hour)}, []client.Account{a1}},
		"over":             {client.Rule{ExpiresAt: now.Add(-time.Hour)}, nil},
		"where it is":      {client.Rule{AccountId: bare.Id}, nil},
		"keys with a tag":  {client.Rule{PublicKeyTag: "mine"}, nil},
		"another key only": {client.Rule{PublicKeyId: 1}, nil},
	} {
		f.data.rules = []client.Rule{c.rule}
		if got := keys[0].spreads(f.data, now); !slices.Equal(idsOf(got), idsOf(c.want)) {
			t.Errorf("%s: %v", name, names(got))
		}
	}
	f.data.rules = []client.Rule{{}}
	w := covered(t)
	f.keep(w, keys)
	w.TestRender(nil)
	if texts := kittest.Texts(w); !strings.Contains(texts, "rule for all keys") || !strings.Contains(texts, accountTitle(a1)) {
		t.Errorf("does not warn:\n%s", texts)
	}
}

// Where a host ends a key, or did already, a rule for all keys may let it in
// for longer. A deploy does not remove it there then.
func TestKeepingAKeyTellsWhereItGetsLonger(t *testing.T) {
	cl := newClient()
	fx := testui.AccessFixture(t, cl)
	bare, a1, a2 := fx.Accounts["bare"], fx.Accounts["a1"], fx.Accounts["a2"]
	line, _ := testui.NewKey(t)
	parts := strings.Fields(line)
	now := time.Now()
	accounts := []client.Account{bare, a1, a2}
	f := newFlow(Deploy, cl, accounts, nil)
	f.read = accounts
	differs := func(at time.Time) client.Difference {
		return client.Difference{Keys: []client.KeyDifference{{Change: client.Removed, Reason: client.ReasonUnknown,
			Algorithm: parts[0], Data: parts[1], Comment: "guest", HostExpiresAt: at}}}
	}
	// without an end, over, and with an end
	f.differences = map[client.AccountId]client.Difference{
		bare.Id: differs(time.Time{}), a1.Id: differs(now.Add(-time.Hour)), a2.Id: differs(now.Add(5 * time.Hour)),
	}
	f.data = data{accounts: accounts}
	keys := f.unknownKeys()
	if len(keys) != 1 {
		t.Fatalf("offers %+v", keys)
	}
	for name, c := range map[string]struct {
		rule client.Rule
		want []client.Account
	}{
		"without an end":       {client.Rule{}, []client.Account{a1, a2}},
		"ends after the host":  {client.Rule{ExpiresAt: now.Add(6 * time.Hour)}, []client.Account{a1, a2}},
		"ends before the host": {client.Rule{ExpiresAt: now.Add(time.Hour)}, []client.Account{a1}},
		"over":                 {client.Rule{ExpiresAt: now.Add(-time.Minute)}, nil},
		"one account":          {client.Rule{AccountId: a2.Id}, []client.Account{a2}},
		"another key only":     {client.Rule{PublicKeyId: 1}, nil},
	} {
		f.data.rules = []client.Rule{c.rule}
		got := keys[0].longer(f.data, now)
		slices.SortFunc(got, func(a, b client.Account) int {
			return slices.Index(idsOf(accounts), a.Id) - slices.Index(idsOf(accounts), b.Id)
		})
		if !slices.Equal(idsOf(got), idsOf(c.want)) {
			t.Errorf("%s: %v", name, names(got))
		}
		if others := keys[0].spreads(f.data, now); len(others) > 0 {
			t.Errorf("%s: also spreads to %v", name, names(others))
		}
	}

	shown := func(rules ...client.Rule) string {
		f.data.rules = rules
		w := covered(t)
		f.keep(w, f.unknownKeys())
		w.TestRender(nil)
		return kittest.Texts(w)
	}
	if texts := shown(client.Rule{}); !strings.Contains(texts, "lets it in longer") || strings.Contains(texts, "a deploy removes it there") {
		t.Errorf("with a rule for all keys:\n%s", texts)
	}
	if texts := shown(); strings.Contains(texts, "lets it in longer") || !strings.Contains(texts, "a deploy removes it there") {
		t.Errorf("without one:\n%s", texts)
	}
	// over everywhere: it cannot be added, so no rule gives it anything
	f.differences = map[client.AccountId]client.Difference{a1.Id: differs(now.Add(-time.Hour))}
	if texts := shown(client.Rule{}); strings.Contains(texts, "lets it in longer") || !strings.Contains(texts, "a deploy removes it there") {
		t.Errorf("over everywhere:\n%s", texts)
	}
}
