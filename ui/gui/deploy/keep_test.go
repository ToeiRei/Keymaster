// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests that no deploy or reread gets in the way while unknown keys
// are being stored.
package deploy

import (
	"context"
	"errors"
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
