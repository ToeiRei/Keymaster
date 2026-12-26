// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/testui"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// hosts fakes the onboarding calls the in-memory client lacks: every host
// has two keys, the second doubtful.
type hosts struct {
	*testui.Client
	// a real key, so the account stores
	private, authorized string
	mu                  sync.Mutex
	logins              []client.BootstrapCredentials
	cancelled           []client.OnboardingId
	selected            []int
}

func (h *hosts) InspectHost(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount, _, host string, port int, user string, cr *client.BootstrapCredentials) (client.HostInspection, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.logins = append(h.logins, client.BootstrapCredentials{Password: slices.Clone(cr.Password), PrivateKey: slices.Clone(cr.PrivateKey), UseAgent: cr.UseAgent})
	return client.HostInspection{Id: 7, Doubtful: []int{1}, Keys: []client.PublicKey{
		{Algorithm: "ssh-ed25519", Data: "AAAAkeepme1", Comment: "alice"},
		{Algorithm: "ssh-rsa", Data: "AAAAdoubt22", Comment: "old"},
	}}, nil
}

func (h *hosts) OnboardAccount(_ context.Context, _ chan<- client.ProgressAccount, id client.OnboardingId, _ string, _ []string, selected []int) (client.Account, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.selected = selected
	return client.Account{Id: 99, Username: "root", Host: "new.example", Port: 22, Connector: "ssh"}, nil
}

func (h *hosts) CancelOnboarding(_ context.Context, id client.OnboardingId) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cancelled = append(h.cancelled, id)
}

func (h *hosts) NewBootstrapKey(context.Context, string) (client.BootstrapKey, error) {
	return client.BootstrapKey{PrivateKey: []byte(h.private), AuthorizedKey: h.authorized}, nil
}

func (h *hosts) state() (logins []client.BootstrapCredentials, cancelled []client.OnboardingId, selected []int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.logins), slices.Clone(h.cancelled), slices.Clone(h.selected)
}

func wizard(t *testing.T) (*hosts, *Page, *gg.Window) {
	authorized, private := testui.NewKey(t)
	cl := &hosts{Client: testui.NewClient(), private: private, authorized: authorized}
	testui.AccessFixture(t, cl.Client)
	p, w := page(t, cl)
	return cl, p, w
}

func TestOnboardKeepsAllButDoubtfulKeys(t *testing.T) {
	cl, _, w := wizard(t)
	kittest.Click(t, w, AddID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, HostID) })
	kittest.Type(t, w, HostID, "new.example")
	kittest.Click(t, w, NextID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, FinishID) })
	if texts := kittest.Texts(w); !strings.Contains(texts, "…Akeepme1 alice") {
		t.Fatalf("found keys not listed:\n%s", texts)
	}
	kittest.Click(t, w, FinishID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "is now managed by Keymaster") })
	logins, cancelled, selected := cl.state()
	if len(logins) != 1 || !logins[0].UseAgent {
		t.Fatalf("logins %+v", logins)
	}
	if !slices.Equal(selected, []int{0}) || len(cancelled) != 0 {
		t.Fatalf("selected %v, cancelled %v", selected, cancelled)
	}
}

func TestOnboardBackDropsTheSession(t *testing.T) {
	cl, _, w := wizard(t)
	kittest.Click(t, w, AddID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, HostID) })
	kittest.Type(t, w, HostID, "new.example")
	kittest.Click(t, w, NextID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, KeepID(1)) })
	kittest.Click(t, w, BackID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, HostID) })
	if !strings.HasSuffix(w.FocusID(), MethodID) {
		t.Fatalf("focus on %q", w.FocusID())
	}
	if _, cancelled, _ := cl.state(); !slices.Equal(cancelled, []client.OnboardingId{7}) {
		t.Fatalf("cancelled %v", cancelled)
	}
}

func TestOnboardManualShowsTheLineThenConnects(t *testing.T) {
	cl, p, w := wizard(t)
	ob := p.newOnboarding()
	ob.o.Method, ob.o.Host = client.OnboardManual, "new.example"
	ob.show(w)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, NextID) })
	kittest.Click(t, w, NextID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ConnectID) })
	if !strings.Contains(kittest.Texts(w), cl.authorized[:30]) {
		t.Fatal("bootstrap line not shown")
	}
	kittest.Click(t, w, ConnectID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, FinishID) })
	if logins, _, _ := cl.state(); len(logins) != 1 || string(logins[0].PrivateKey) != cl.private {
		t.Fatalf("logins %+v", logins)
	}
	// leaving drops the session and wipes the throwaway key
	key := ob.bootstrap.PrivateKey
	kittest.Key(t, w, FinishID, gg.KeyEscape)
	kittest.Pump(t, w, func() bool { return !w.DialogIsVisible() })
	if _, cancelled, _ := cl.state(); len(cancelled) != 1 || string(key) == cl.private {
		t.Fatalf("cancelled %v, key %q", cancelled, key)
	}
}

func TestOnboardLaterShowsTheGeneratedLine(t *testing.T) {
	cl, p, w := wizard(t)
	ob := p.newOnboarding()
	ob.o.Method, ob.o.Host = client.OnboardLater, "later.example"
	ob.show(w)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, LoginKeyID) })
	kittest.Click(t, w, NextID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, LineOKID) })
	accounts, err := cl.ListAccounts(context.Background())
	if err != nil || !slices.ContainsFunc(accounts, func(a client.Account) bool { return a.Host == "later.example" }) {
		t.Fatalf("not stored: %v", err)
	}
}
