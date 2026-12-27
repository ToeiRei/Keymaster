// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package guard

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/toeirei/keymaster/v2/api"
)

// core is a service whose operations run until told to stop.
type core struct {
	api.Service
	calls []string
	block chan struct{}
}

func (c *core) called(name string) error {
	c.calls = append(c.calls, name)
	return nil
}

func (c *core) EditAccount(context.Context, api.AccountId, api.AccountData) (api.Account, error) {
	return api.Account{}, c.called("edit")
}
func (c *core) SetAccountActive(context.Context, api.AccountId, bool) (api.Account, error) {
	<-c.block
	return api.Account{}, c.called("set active")
}
func (c *core) RenameTag(context.Context, string, string) error { return c.called("rename") }
func (c *core) UpdateTag(context.Context, string, string, string) error {
	return c.called("update tag")
}
func (c *core) ListAccounts(context.Context) ([]api.Account, error) { return nil, c.called("list") }
func (c *core) MaintainDatabase(context.Context) error {
	<-c.block
	return c.called("maintain")
}

func caller(t *testing.T, session string) context.Context {
	return api.WithActor(api.WithSession(t.Context(), session), api.Actor{User: session, Host: "pc", Referer: "tui"})
}

func edit(s *Service, ctx context.Context, id api.AccountId) error {
	_, err := s.EditAccount(ctx, id, api.AccountData{})
	return err
}

func TestALeaseKeepsOthersFromWriting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := Wrap(&core{})
		anna, ben := caller(t, "anna"), caller(t, "ben")
		id, err := s.LeaseRecord(anna, api.Record{Kind: api.AccountRecord, Id: 1})
		if err != nil {
			t.Fatal(err)
		}
		busy := edit(s, ben, 1)
		if !errors.Is(busy, api.ErrBusy) || !strings.Contains(busy.Error(), "anna@pc (tui)") {
			t.Errorf("ben's write: %v", busy)
		}
		if _, err := s.LeaseRecord(ben, api.Record{Kind: api.AccountRecord, Id: 1}); !errors.Is(err, api.ErrBusy) {
			t.Errorf("ben's lease: %v", err)
		}
		// a rename would come back with anna's save
		if err := s.RenameTag(ben, "a", "b"); !errors.Is(err, api.ErrBusy) {
			t.Errorf("ben's rename: %v", err)
		}
		for what, err := range map[string]error{"anna's write": edit(s, anna, 1), "another account": edit(s, ben, 2)} {
			if err != nil {
				t.Errorf("%s: %v", what, err)
			}
		}
		if _, err := s.ListAccounts(ben); err != nil {
			t.Errorf("reading: %v", err)
		}

		s.ReleaseLease(ben, id) // not ben's to end
		if err := edit(s, ben, 1); !errors.Is(err, api.ErrBusy) {
			t.Errorf("ben ended anna's lease: %v", err)
		}
		s.ReleaseLease(anna, id)
		if err := edit(s, ben, 1); err != nil {
			t.Errorf("after the release: %v", err)
		}
	})
}

func TestALeaseEndsUnlessRenewed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := Wrap(&core{})
		anna, ben := caller(t, "anna"), caller(t, "ben")
		id, _ := s.LeaseRecord(anna, api.Record{Kind: api.TagRecord, Name: "Web"})
		time.Sleep(api.LeaseTTL - time.Second)
		if err := s.RenewLease(anna, id); err != nil {
			t.Fatal(err)
		}
		time.Sleep(api.LeaseTTL - time.Second)
		if err := s.UpdateTag(ben, "web", "", ""); !errors.Is(err, api.ErrBusy) {
			t.Errorf("renewed lease: %v", err)
		}
		time.Sleep(time.Second)
		if err := s.RenewLease(anna, id); !errors.Is(err, api.ErrLeaseLost) {
			t.Errorf("renewing too late: %v", err)
		}
		if err := s.UpdateTag(ben, "web", "", ""); err != nil {
			t.Errorf("after the lease ended: %v", err)
		}
	})
}

func TestTheEndOfASessionEndsItsLeases(t *testing.T) {
	s := Wrap(&core{})
	for i, session := range []string{"anna", "anna", "carl"} {
		if _, err := s.LeaseRecord(caller(t, session), api.Record{Kind: api.AccountRecord, Id: i + 1}); err != nil {
			t.Fatal(err)
		}
	}
	s.EndSession("anna")
	ben := caller(t, "ben")
	if err := errors.Join(edit(s, ben, 1), edit(s, ben, 2)); err != nil {
		t.Error(err)
	}
	if err := edit(s, ben, 3); !errors.Is(err, api.ErrBusy) {
		t.Errorf("carl's lease ended too: %v", err)
	}
}

func TestAnOperationRunsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &core{block: make(chan struct{})}
		s := Wrap(c)
		anna, ben := caller(t, "anna"), caller(t, "ben")
		changed, maintained := make(chan error, 1), make(chan error, 1)
		go func() { _, err := s.SetAccountActive(anna, 1, true); changed <- err }()
		synctest.Wait()
		go func() { maintained <- s.MaintainDatabase(anna) }()
		synctest.Wait()

		// refused already while it waits for the change before it
		for what, err := range map[string]error{"a write": edit(s, ben, 1), "her own write": edit(s, anna, 1), "an operation": s.MaintainDatabase(ben)} {
			if !errors.Is(err, api.ErrBusy) || !strings.Contains(err.Error(), "anna@pc") {
				t.Errorf("%s: %v", what, err)
			}
		}
		if _, err := s.OnboardAccount(ben, nil, 1, "", nil, nil); !errors.Is(err, api.ErrBusy) {
			t.Errorf("onboarding: %v", err)
		}
		credentials := &api.BootstrapCredentials{Password: []byte("secret")}
		if _, err := s.InspectHost(ben, nil, nil, "", "", 1, "", credentials); !errors.Is(err, api.ErrBusy) || credentials.Password != nil {
			t.Errorf("inspecting: %v, password %q", err, credentials.Password)
		}
		if _, err := s.ListAccounts(ben); err != nil {
			t.Errorf("reading: %v", err)
		}

		close(c.block)
		if err := errors.Join(<-changed, <-maintained); err != nil {
			t.Fatal(err)
		}
		if err := edit(s, ben, 1); err != nil {
			t.Errorf("after the operation: %v", err)
		}
		want := []string{"list", "set active", "maintain", "edit"}
		if !reflect.DeepEqual(c.calls, want) {
			t.Errorf("calls %q, want %q", c.calls, want)
		}
	})
}

func TestACancelledOperationDoesNotWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &core{block: make(chan struct{})}
		s := Wrap(c)
		changed := make(chan struct{})
		go func() { _, _ = s.SetAccountActive(t.Context(), 1, true); close(changed) }()
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := s.MaintainDatabase(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("maintenance: %v", err)
		}
		if err := edit(s, t.Context(), 2); err != nil {
			t.Errorf("a write after it: %v", err)
		}
		close(c.block)
		<-changed
	})
}

// unguarded are the methods callers may use at any time: they read, or touch
// only what belongs to the caller.
var unguarded = map[string]bool{
	"Close": true, "GetPublicKey": true, "GetPublicKeys": true, "ListPublicKeys": true, "ListAccountKeys": true,
	"GetAccount": true, "GetAccounts": true, "ListAccounts": true, "ListAccountsDirty": true, "ListKeyAccounts": true,
	"ListAccountAccess": true, "AccountHostInfo": true, "ListServers": true, "ListAccountHealth": true, "IsAccountDirty": true,
	"ListTags": true, "ListRules": true, "ListAuditLogs": true, "ListConnectorKeys": true, "ConnectorSecretFields": true,
	"NewBootstrapKey": true, "CancelOnboarding": true, "ExportData": true,
	"ServerFingerprint": true, "ListDevices": true, "ListDeviceAuditLogs": true, "DeviceActivity": true, "PreviewRollback": true,
	// who may use the server does not wait for what a device is doing with it
	"AddDevice": true, "LockDevice": true, "UnlockDevice": true, "RemoveDevice": true, "SetServerPassword": true,
}

// TestEveryMethodIsDecided makes adding a method to api.Service a choice:
// the embedding would let it through unguarded without a word.
func TestEveryMethodIsDecided(t *testing.T) {
	guarded := map[string]bool{}
	for _, name := range []string{"guard.go", "methods.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil {
				guarded[fn.Name.Name] = true
			}
		}
	}
	iface := reflect.TypeFor[api.Service]()
	for i := range iface.NumMethod() {
		if name := iface.Method(i).Name; guarded[name] == unguarded[name] {
			t.Errorf("%s has to be either guarded or listed as unguarded", name)
		}
	}
	for name := range unguarded {
		if _, ok := iface.MethodByName(name); !ok {
			t.Errorf("unguarded %s is not a api.Service method", name)
		}
	}
}
