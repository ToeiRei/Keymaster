// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/core/db"
	"github.com/uptrace/bun"
)

// memoryHosts is a connector whose hosts remember what is on them. Version n
// of a system key is a secret that was rotated n times.
type memoryHosts struct {
	connector.Connector // the mock, for its secret

	mu    sync.Mutex
	hosts map[string]*memoryHost
}

type memoryHost struct {
	accepts []int // the versions of the system key that log in
	records string
	// step counts what is asked of the host; at stepAt, at is called after it.
	step, stepAt int
	at           func() error
}

type textCache string

func (c textCache) Serialize() (string, error) { return string(c), nil }

var memory = sync.OnceValue(func() *memoryHosts {
	mock, err := connector.Resolve("mock")
	if err != nil {
		panic(err)
	}
	m := &memoryHosts{Connector: mock, hosts: map[string]*memoryHost{}}
	connector.Register("memory", m)
	return m
})

func (m *memoryHosts) ParseCache(raw string) (connector.Cache, error) { return textCache(raw), nil }

func (m *memoryHosts) host(name string) *memoryHost {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hosts[name]
}

func (h *memoryHost) did() error {
	if h.step++; h.step == h.stepAt {
		return h.at()
	}
	return nil
}

func versionOf(s connector.Secret) int {
	raw, _ := s.Serialize()
	var n int
	if _, after, ok := strings.Cut(raw, `"rotations":`); ok {
		_, _ = fmt.Sscan(strings.TrimRight(after, "}"), &n)
	}
	return n
}

func content(d connector.DeployData) string {
	var b strings.Builder
	for _, r := range d.Records {
		fmt.Fprintf(&b, "%s %s;", r.Algorithm, r.Data)
	}
	return b.String()
}

func written(d connector.DeployData) textCache {
	return textCache(fmt.Sprintf("%d %s", versionOf(d.Secret), content(d)))
}

func (h *memoryHost) login(ctx context.Context, s connector.Secret) error {
	if err := errors.Join(h.did(), ctx.Err()); err != nil {
		return err
	}
	if !slices.Contains(h.accepts, versionOf(s)) {
		return fmt.Errorf("the host takes %v, not %d", h.accepts, versionOf(s))
	}
	return nil
}

func (m *memoryHosts) Deploy(ctx context.Context, d connector.DeployData, to connector.ConnectionData, _ connector.UserRequester, _ chan<- connector.Progress) (connector.Cache, error) {
	h := m.host(to.Host)
	if err := h.login(ctx, d.Secret); err != nil {
		return nil, err
	}
	h.accepts, h.records = []int{versionOf(d.Secret)}, content(d)
	if err := h.did(); err != nil {
		return nil, err
	}
	return written(d), nil
}

func (m *memoryHosts) Verify(ctx context.Context, d connector.DeployData, to connector.ConnectionData, _ connector.UserRequester, _ chan<- connector.Progress) (bool, connector.Cache, error) {
	h := m.host(to.Host)
	if err := h.login(ctx, d.Secret); err != nil {
		return false, nil, err
	}
	found := textCache(fmt.Sprintf("%d %s", versionOf(d.Secret), h.records))
	return found == written(d), found, nil
}

func (m *memoryHosts) VerifyOffline(_ context.Context, d connector.DeployData) (bool, error) {
	return d.Cache == written(d), nil
}

func (m *memoryHosts) Decommission(ctx context.Context, d connector.DeployData, to connector.ConnectionData, _ connector.UserRequester, _ chan<- connector.Progress) error {
	h := m.host(to.Host)
	if len(h.accepts) == 0 {
		return nil
	}
	if err := h.login(ctx, d.Secret); err != nil {
		return err
	}
	h.accepts = nil
	return h.did()
}

func (m *memoryHosts) RotateKey(ctx context.Context, d connector.DeployData, to connector.ConnectionData, _ string, _ connector.UserRequester, _ chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	h := m.host(to.Host)
	if err := h.login(ctx, d.Secret); err != nil {
		return nil, nil, err
	}
	next, err := m.ParseSecret(fmt.Sprintf(`{"succeed":true,"rotations":%d}`, versionOf(d.Secret)+1))
	if err != nil {
		return nil, nil, err
	}
	h.accepts = []int{versionOf(d.Secret), versionOf(next)}
	if err := h.did(); err != nil {
		h.accepts = h.accepts[:1] // as the contract says
		return nil, nil, err
	}
	return next, textCache("rotating"), nil
}

// BeginOnboarding finds key1 on the host.
func (m *memoryHosts) BeginOnboarding(_ context.Context, to connector.ConnectionData, _ []connector.Cache, _ *connector.BootstrapCredentials, _ connector.UserRequester, _ chan<- connector.Progress) (connector.OnboardingSession, error) {
	return &memoryTakeover{m, m.host(to.Host)}, nil
}

type memoryTakeover struct {
	m *memoryHosts
	h *memoryHost
}

func (o *memoryTakeover) ExistingKeys() []connector.DeployRecord {
	return []connector.DeployRecord{{Algorithm: "ssh-ed25519", Data: strings.Fields(key1)[1], Comment: "found"}}
}
func (o *memoryTakeover) Skipped() []string { return nil }
func (o *memoryTakeover) Close()            {}

func (o *memoryTakeover) Complete(_ context.Context, records []connector.DeployRecord, _ int, _ chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	secret, err := o.m.ParseSecret(`{"succeed":true}`)
	if err != nil {
		return nil, nil, err
	}
	d := connector.DeployData{Records: records, Secret: secret}
	o.h.accepts, o.h.records = []int{0}, content(d)
	return secret, written(d), o.h.did()
}

// newManaged is an account on a memoryHost that has its keys, and another key
// waiting to be deployed.
func newManaged(t *testing.T) (*story, *memoryHost, api.AccountId) {
	s := newStory(t)
	m, h, ctx := memory(), &memoryHost{accepts: []int{0}}, t.Context()
	m.mu.Lock()
	m.hosts[t.Name()] = h
	m.mu.Unlock()
	a := must(s.CreateAccount(ctx, "root", t.Name(), 22, "", "memory", map[string]string{"succeed": "true"}))(s)
	k := must(s.CreatePublicKey(ctx, key1, "a", "", time.Time{}))(s)
	must(s.CreateRule(ctx, api.Rule{PublicKeyId: k.Id, AccountId: a.Id}))(s)
	s.ok(quietly(func(p chan<- api.ProgressAccount) error { return s.DeployAccount(ctx, nil, p, a.Id) }))
	k = must(s.CreatePublicKey(ctx, key2, "b", "", time.Time{}))(s)
	must(s.CreateRule(ctx, api.Rule{PublicKeyId: k.Id, AccountId: a.Id}))(s)
	h.step = 0
	return s, h, a.Id
}

func quietly(op func(chan<- api.ProgressAccount) error) error {
	progress := make(chan api.ProgressAccount)
	var err error
	go func() {
		defer close(progress)
		err = op(progress)
	}()
	for range progress {
	}
	return err
}

var hostOperations = map[string]func(ctx context.Context, s *story, id api.AccountId) error{
	"account.deploy": func(ctx context.Context, s *story, id api.AccountId) error {
		return quietly(func(p chan<- api.ProgressAccount) error { return s.DeployAccount(ctx, nil, p, id) })
	},
	"account.verify": func(ctx context.Context, s *story, id api.AccountId) error {
		return quietly(func(p chan<- api.ProgressAccount) error { return s.VerifyAccount(ctx, nil, p, id) })
	},
	"account.rotate_key": func(ctx context.Context, s *story, id api.AccountId) error {
		return quietly(func(p chan<- api.ProgressAccount) error { return s.RotateAccountKey(ctx, nil, p, id, "") })
	},
	"account.decommission": func(ctx context.Context, s *story, id api.AccountId) error {
		return quietly(func(p chan<- api.ProgressAccount) error { return s.DecommissionAccount(ctx, nil, p, id, false) })
	},
}

// Whatever goes wrong during an operation on a host, Keymaster still gets in,
// does not take the host for up to date when it is not, and can finish.
func checkManaged(s *story, h *memoryHost, id api.AccountId, what string) {
	s.Helper()
	ctx := context.Background()
	var stored db.AccountModel
	err := s.bun.NewSelect().Model(&stored).Where("id = ?", int(id)).Scan(ctx)
	if err != nil {
		if len(h.accepts) != 0 {
			s.Errorf("%s: the account is gone, but its host still takes %v", what, h.accepts)
		}
		return
	}
	if len(h.accepts) == 0 {
		s.ok(hostOperations["account.decommission"](ctx, s, id))
		if _, err := s.GetAccount(ctx, id); err == nil {
			s.Errorf("%s: the account stays", what)
		}
		return
	}
	secret := must(memory().ParseSecret(stored.ConnectorSecret))(s)
	version := versionOf(secret)
	if !slices.Contains(h.accepts, version) {
		s.Errorf("%s: Keymaster is locked out: it has %d, the host takes %v", what, version, h.accepts)
		return
	}
	if stored.Serial != version+1 {
		s.Errorf("%s: serial %d for key %d", what, stored.Serial, version)
	}
	want := "ssh-ed25519 " + strings.Fields(key1)[1] + ";ssh-ed25519 " + strings.Fields(key2)[1] + ";"
	if dirty := must(s.IsAccountDirty(ctx, id))(s); !dirty && (h.records != want || len(h.accepts) != 1) {
		s.Errorf("%s: up to date, but the host takes %v and has %q", what, h.accepts, h.records)
	}
	s.ok(hostOperations["account.deploy"](ctx, s, id))
	if h.records != want || !slices.Equal(h.accepts, []int{version}) || must(s.IsAccountDirty(ctx, id))(s) {
		s.Errorf("%s: another deploy left %v and %q", what, h.accepts, h.records)
	}
}

// outcome is the last audit entry of what happened, "" if there is none.
func outcome(s *story, action string) string {
	for _, l := range must(s.ListAuditLogs(context.Background(), 0, 0))(s) {
		if l.Action == action {
			for _, d := range l.Details {
				if d.Key == "result" {
					return d.Value
				}
			}
		}
	}
	return ""
}

func TestAHostStaysReachableWhateverFails(t *testing.T) {
	for action, operation := range hostOperations {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			// the database
			for n, more := 1, true; more; n++ {
				t.Run(fmt.Sprint("statement ", n), func(t *testing.T) {
					s, h, id := newManaged(t)
					hook := &failAt{n: n}
					s.bun = s.bun.(*bun.DB).WithQueryHook(hook)
					err := operation(t.Context(), s, id)
					hook.n = 0
					if more = hook.failed != ""; !more && action != "account.verify" { // which finds the waiting key missing
						s.ok(err)
					}
					if err == nil && outcome(s, action) != "success" {
						t.Errorf("it worked, but the audit log says %q", outcome(s, action))
					}
					checkManaged(s, h, id, hook.failed)
				})
			}
			// the host fails, or the user cancels
			for _, how := range []string{"fails", "cancels"} {
				for n, more := 1, true; more; n++ {
					t.Run(fmt.Sprintf("%s at %d", how, n), func(t *testing.T) {
						s, h, id := newManaged(t)
						ctx, cancel := context.WithCancel(t.Context())
						defer cancel()
						more, h.stepAt = false, n
						h.at = func() error {
							if more = true; how == "cancels" {
								cancel()
								return nil
							}
							return errors.New("connection lost")
						}
						before := len(must(s.ListAuditLogs(t.Context(), 0, 0))(s))
						err := operation(ctx, s, id)
						h.stepAt = 0
						logs := must(s.ListAuditLogs(t.Context(), 0, 0))(s)
						got := outcome(s, action)
						if (err == nil) != (got == "success") || len(logs) < before+2 {
							t.Errorf("returned %v, but the audit log says %q (%d entries)", err, got, len(logs)-before)
						}
						// step 1 is the login, before which nothing happened
						if how == "cancels" && n > 1 && action != "account.verify" && err != nil {
							t.Errorf("the host was changed already, but cancelling returned %v", err)
						}
						checkManaged(s, h, id, fmt.Sprint(how, " at ", n))
					})
				}
			}
		})
	}
}

// onboard takes over the host called t.Name().
func onboard(ctx context.Context, s *story, h *memoryHost) (api.Account, error) {
	s.Helper()
	m := memory()
	m.mu.Lock()
	m.hosts[s.Name()] = h
	m.mu.Unlock()
	var found api.HostInspection
	s.ok(quietly(func(p chan<- api.ProgressAccount) (err error) {
		found, err = s.InspectHost(ctx, nil, p, "memory", s.Name(), 22, "root", nil)
		return err
	}))
	var a api.Account
	err := quietly(func(p chan<- api.ProgressAccount) (err error) {
		a, err = s.OnboardAccount(ctx, p, found.Id, "", nil, []int{0})
		return err
	})
	return a, err
}

// The host is taken over by then, so Keymaster has to know it.
func TestAHostTakenOverIsStoredThoughCancelled(t *testing.T) {
	s := newStory(t)
	ctx, cancel := context.WithCancel(t.Context())
	a := must(onboard(ctx, s, &memoryHost{stepAt: 1, at: func() error { cancel(); return nil }}))(s)
	if must(s.IsAccountDirty(t.Context(), a.Id))(s) {
		t.Error("it is outdated")
	}
}

// A rule gives an expired key to nobody, so onboarding with that key gives
// it one of its own, which works again when the key does.
func TestOnboardingWithAnExpiredKeyAddsARule(t *testing.T) {
	s := newStory(t)
	k := must(s.CreatePublicKey(t.Context(), key1, "old", "", time.Now().Add(-time.Hour)))(s)
	must(s.CreateRule(t.Context(), api.Rule{PublicKeyId: k.Id}))(s)
	a := must(onboard(t.Context(), s, &memoryHost{}))(s)
	rules := must(s.ListRules(t.Context(), true))(s)
	if len(rules) != 2 || rules[1].AccountId != a.Id || rules[1].PublicKeyId != k.Id {
		t.Errorf("rules %+v", rules)
	}
}

func TestAnotherConnectorIsAnotherKey(t *testing.T) {
	s, _, id := newManaged(t)
	a := must(s.UpdateAccount(t.Context(), id, "root", t.Name(), 22, "", "mock", map[string]string{"succeed": "true"}))(s)
	if a.Serial != 2 {
		t.Errorf("serial %d", a.Serial)
	}
}
