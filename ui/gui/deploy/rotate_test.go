// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the choice of the type of a new system key and its rotation.

package deploy

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// rotated keeps which accounts got which type of key.
type rotated struct {
	*testui.Client
	mu  sync.Mutex
	got map[client.AccountId]string
}

func (r *rotated) RotateAccountKey(ctx context.Context, ur client.UserRequester, progress chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
	r.mu.Lock()
	r.got[id] = keyType
	r.mu.Unlock()
	return r.Client.RotateAccountKey(ctx, ur, progress, id, keyType)
}

func (r *rotated) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.got)
}

// Each type Keymaster can make is explained, so that none is only an ID.
func TestEveryTypeOfKeyIsExplained(t *testing.T) {
	kittest.Window(t, nil, func(*gg.Window) gg.View { return gg.Row(gg.ContainerCfg{}) })
	recommended := 0
	for _, typ := range client.RotateKeyTypes {
		c := keyChoice(typ)
		if c.Label == "" || c.Label == typ || c.Hint == "" || strings.HasPrefix(c.Hint, "gui.") {
			t.Errorf("%q: %+v", typ, c)
		}
		if c.Tone == kit.ToneGood {
			recommended++
		}
	}
	if recommended != 1 {
		t.Errorf("%d types are recommended, want one", recommended)
	}
	if c := keyChoice("new-type"); c.Label != "new-type" {
		t.Errorf("a type nobody explained yet: %+v", c)
	}
}

func TestRotateAsksForTheTypeAndThenChangesEachKey(t *testing.T) {
	cl := &rotated{Client: newClient(), got: map[client.AccountId]string{}}
	fx := testui.AccessFixture(t, cl.Client)
	accounts := []client.Account{fx.Accounts["a1"], fx.Accounts["a2"]}
	w := covered(t)
	w.TestRender(nil)
	Rotate(w, cl, accounts, nil)
	w.TestRender(nil)
	if cl.count() != 0 {
		t.Fatal("rotated before a type was chosen")
	}
	i := slices.Index(client.RotateKeyTypes, "ecdsa-p256")
	kittest.Click(t, w, kit.ChooseID(i))
	kittest.Pump(t, w, func() bool { return cl.count() == len(accounts) })
	for _, a := range accounts {
		if cl.got[a.Id] != "ecdsa-p256" {
			t.Errorf("%s got a %q key", a.Address(), cl.got[a.Id])
		}
	}
}
