// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"connectrpc.com/connect"
	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1/keymasterv1connect"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/remote"
	"github.com/toeirei/keymaster/v2/server"
)

// browser calls the admin UI from an address, with the cookies it was given.
type browser struct {
	t       *testing.T
	handler http.Handler
	from    string
	header  http.Header
	cookie  *http.Cookie
}

func (b *browser) request(r *http.Request) *http.Response {
	r.RemoteAddr = b.from
	for name, values := range b.header {
		r.Header[name] = values
	}
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.handler.ServeHTTP(w, r)
	res := w.Result()
	for _, c := range res.Cookies() {
		b.cookie = c
		if c.MaxAge < 0 {
			b.cookie = nil
		}
	}
	return res
}

func (b *browser) get(path string) *http.Response {
	return b.request(httptest.NewRequest(http.MethodGet, "http://admin.test"+path, nil))
}

// Do implements [connect.HTTPClient].
func (b *browser) Do(r *http.Request) (*http.Response, error) {
	served := httptest.NewRequest(r.Method, r.URL.String(), r.Body).WithContext(r.Context())
	served.Header = r.Header.Clone()
	return b.request(served), nil
}

func (b *browser) calls() keymasterv1connect.AdminServiceClient {
	return keymasterv1connect.NewAdminServiceClient(b, "http://admin.test", connect.WithProtoJSON())
}

func (b *browser) login(r *pb.AdminLoginRequest) error {
	_, err := b.calls().Login(b.t.Context(), r)
	return sent(err)
}

func withCode(code string) *pb.AdminLoginRequest {
	return &pb.AdminLoginRequest{With: &pb.AdminLoginRequest_Code{Code: code}}
}

func withPassword(password string) *pb.AdminLoginRequest {
	return &pb.AdminLoginRequest{With: &pb.AdminLoginRequest_Password{Password: password}}
}

// unlock gives the password again.
func (b *browser) unlock(password string) {
	b.t.Helper()
	if _, err := b.calls().Unlock(b.t.Context(), &pb.UnlockRequest{Password: password}); err != nil {
		b.t.Fatal(err)
	}
}

// status tells whether the browser is logged in.
func (b *browser) status() error {
	_, err := b.calls().GetStatus(b.t.Context(), &pb.GetStatusRequest{})
	return sent(err)
}

// sent is the error the server sent.
func sent(err error) error {
	if failed, ok := errors.AsType[*connect.Error](err); ok {
		for _, d := range failed.Details() {
			if v, err := d.Value(); err == nil {
				if e, ok := v.(*pb.Error); ok {
					return rpc.ToError(e)
				}
			}
		}
	}
	return err
}

func (g *gate) CheckAdminPassword(ctx context.Context, password string, again bool) error {
	if err := g.VerifyAdminPassword(ctx, password); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !again {
		g.passwordLogins++
	}
	return nil
}

func (g *gate) AdminPasswordMark(context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return "mark of " + g.password, nil
}

func (g *gate) VerifyAdminPassword(ctx context.Context, password string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tries++
	g.admin, _ = api.ActorOf(ctx)
	if password != g.password {
		return api.ErrPasswordWrong
	}
	return nil
}

func (g *gate) BackupTaken(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.backups++
	return nil
}

func (g *gate) DatabaseInfo(context.Context) (api.DatabaseInfo, error) {
	return api.DatabaseInfo{Type: "sqlite", Place: "/data/km.db"}, nil
}

func (g *gate) AdminLoggedIn(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.admin, _ = api.ActorOf(ctx)
	return nil
}

func (g *gate) AdminPasskeyLoggedIn(ctx context.Context) error {
	return g.AdminLoggedIn(ctx)
}

func (g *gate) AdminPasskeyLoginFailed(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.admin, _ = api.ActorOf(ctx)
	g.passkeyFailures++
	return nil
}

func (g *gate) AdminPasskeyChanged(_ context.Context, _ string, added bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.passkeyChanges = append(g.passkeyChanges, added)
	return nil
}

const strong = "correct horse"

// serveAdmin is a server for devices with an admin UI for 192.168.1.0/24.
func serveAdmin(t *testing.T) (f *far, open func(from string) *browser) {
	t.Helper()
	return serveAdminWith(t, server.Backups{})
}

func serveAdminWith(t *testing.T, backups server.Backups, more ...func(*server.Admin)) (f *far, open func(from string) *browser) {
	t.Helper()
	f = serveFar(t, server.Remote{NoSecondFactor: true})
	f.gate.password = strong
	f.core.Overwrites.ServerFingerprint = func(context.Context) (string, error) { return f.fingerprint(), nil }
	rules := server.Admin{
		Gate: f.gate, URL: "https://:8444/", Encrypted: true, Version: "1", Backups: backups,
		Files:           fstest.MapFS{"index.html": {Data: []byte("page")}, "assets/a-1.js": {Data: []byte("script")}, "licenses.md": {Data: []byte("x")}},
		TrustedNetworks: []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")},
		TrustedProxies:  []netip.Prefix{netip.MustParsePrefix("10.0.0.1/32")},
	}
	for _, change := range more {
		change(&rules)
	}
	handler, err := f.api.Admin(rules)
	if err != nil {
		t.Fatal(err)
	}
	return f, func(from string) *browser { return &browser{t: t, handler: handler, from: from, header: http.Header{}} }
}

func adminLink(t *testing.T, c client.Client) string {
	t.Helper()
	l, err := client.CreateAdminLink(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if l.URL != "https://:8444/" || l.Code == "" {
		t.Errorf("link %+v", l)
	}
	return l.Code
}

func TestTheAdminUIIsForThisMachineAndTrustedNetworks(t *testing.T) {
	_, open := serveAdmin(t)
	for _, c := range []struct {
		from, forwarded string
		want            int
	}{
		{"127.0.0.1:1", "", 200},
		{"[::1]:1", "", 200},
		{"192.168.1.7:1", "", 200},
		{"[::ffff:192.168.1.7]:1", "", 200},
		{"100.64.0.7:1", "", 403},
		{"100.64.0.7:1", "192.168.1.7", 403},
		{"100.64.0.7:1", "127.0.0.1", 403},
		// a proxy here that nobody told us about
		{"127.0.0.1:1", "100.64.0.7", 403},
		{"127.0.0.1:1", "127.0.0.1", 403},
		{"10.0.0.1:1", "192.168.1.7", 200},
		{"10.0.0.1:1", "192.168.1.7, 100.64.0.7", 403},
		{"10.0.0.1:1", "", 403},
	} {
		b := open(c.from)
		if c.forwarded != "" {
			b.header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := b.get("/").StatusCode; got != c.want {
			t.Errorf("from %s for %q: %d, want %d", c.from, c.forwarded, got, c.want)
		}
		if err := b.login(withPassword(strong)); (err == nil) != (c.want == 200) {
			t.Errorf("login from %s for %q: %v", c.from, c.forwarded, err)
		}
	}
	// a login does not travel
	b := open("192.168.1.7:1")
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	if b.from = "100.64.0.7:1"; b.status() == nil {
		t.Error("the cookie works from elsewhere")
	}
}

func TestALinkLogsInOnceAndSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, open := serveAdmin(t)
		b := open("192.168.1.7:1")
		if err := b.status(); !errors.Is(err, api.ErrAdminLogin) {
			t.Errorf("before the login: %v", err)
		}
		// the page goes by the code
		if _, err := b.calls().GetStatus(t.Context(), &pb.GetStatusRequest{}); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Errorf("before the login: %v", connect.CodeOf(err))
		}
		phone := f.login()
		code := adminLink(t, phone)
		if err := b.login(withCode(code)); err != nil {
			t.Fatal(err)
		}
		if a := f.gate.admin; a.User != "phone" || a.Device != 1 || a.Host != "192.168.1.7" {
			t.Errorf("logged in as %+v", a)
		}
		if c := b.cookie; !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
			t.Errorf("cookie %+v", c)
		}
		if err := b.status(); err != nil {
			t.Error(err)
		}
		if err := open("192.168.1.8:1").login(withCode(code)); !errors.Is(err, api.ErrAdminLink) {
			t.Errorf("a used link: %v", err)
		}
		code = adminLink(t, phone)
		time.Sleep(time.Minute)
		if err := open("192.168.1.8:1").login(withCode(code)); !errors.Is(err, api.ErrAdminLink) {
			t.Errorf("an old link: %v", err)
		}
		if err := open("192.168.1.8:1").login(withCode("")); !errors.Is(err, api.ErrAdminLink) {
			t.Errorf("no code: %v", err)
		}
	})
}

func TestALinkIsCritical(t *testing.T) {
	f := serveFar(t, server.Remote{})
	if _, err := client.CreateAdminLink(t.Context(), f.login()); !errors.Is(err, api.ErrPasswordNeeded) {
		t.Errorf("without the password: %v", err)
	}
	f = serveFar(t, server.Remote{NoSecondFactor: true})
	if _, err := client.CreateAdminLink(t.Context(), f.login()); !errors.Is(err, api.ErrAdminOff) {
		t.Errorf("without an admin UI: %v", err)
	}
}

func TestABrowserIsLoggedInForAWhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, open := serveAdmin(t)
		b := open("192.168.1.7:1")
		login := func() {
			t.Helper()
			if err := b.login(withPassword(strong)); err != nil {
				t.Fatal(err)
			}
		}
		login()
		time.Sleep(30 * time.Minute)
		if err := b.status(); !errors.Is(err, api.ErrAdminLogin) {
			t.Errorf("after a pause: %v", err)
		}
		login()
		for range 3 {
			time.Sleep(10 * time.Minute)
			// the page asks by itself; nobody has to be there
			b.header = http.Header{"Keymaster-Refresh": {"1"}}
			err := b.status()
			b.header = nil
			if errors.Is(err, api.ErrAdminLogin) {
				break
			}
		}
		if err := b.status(); !errors.Is(err, api.ErrAdminLogin) {
			t.Errorf("a page kept it logged in: %v", err)
		}
		login()
		for range 47 {
			time.Sleep(15 * time.Minute)
			if err := b.status(); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(15 * time.Minute)
		if err := b.status(); !errors.Is(err, api.ErrAdminLogin) {
			t.Errorf("after half a day: %v", err)
		}
		login()
		old := *b.cookie
		if _, err := b.calls().Logout(t.Context(), &pb.AdminLogoutRequest{}); err != nil || b.cookie != nil {
			t.Errorf("logout: %v, cookie %v", err, b.cookie)
		}
		b.cookie = &old
		if err := b.status(); !errors.Is(err, api.ErrAdminLogin) {
			t.Errorf("after the logout: %v", err)
		}
	})
}

func TestAdminPasswordsAreSlowedDownAndStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, open := serveAdmin(t)
		b := open("192.168.1.7:1")
		// a PIN is refused before anyone looks whether it is right
		for _, weak := range []string{"", "123456", "1234567890123", "short"} {
			f.gate.password = weak
			if err := b.login(withPassword(weak)); !errors.Is(err, api.ErrAdminPIN) {
				t.Errorf("%q: %v", weak, err)
			}
		}
		if f.gate.tries != 0 {
			t.Error("a PIN was tried")
		}
		f.gate.password = strong
		start := time.Now()
		for i := range api.MaxUnlockAttempts {
			if err := b.login(withPassword("wrong password")); !errors.Is(err, api.ErrPasswordWrong) {
				t.Fatalf("attempt %d: %v", i, err)
			}
		}
		if took := time.Since(start); took < 90*time.Second {
			t.Errorf("ten attempts took %v", took)
		}
		if err := b.login(withPassword(strong)); !errors.Is(err, api.ErrAdminPaused) || f.gate.tries != api.MaxUnlockAttempts {
			t.Errorf("after too many: %v, %d tries", err, f.gate.tries)
		}
		if err := b.login(withCode(adminLink(t, f.login()))); err != nil {
			t.Errorf("a link still works: %v", err)
		}
		if err := open("192.168.1.8:1").login(withPassword(strong)); err != nil {
			t.Errorf("after the link: %v", err)
		}
	})
}

func TestOtherPagesCannotUseTheLogin(t *testing.T) {
	_, open := serveAdmin(t)
	b := open("127.0.0.1:1")
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	for name, values := range map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.test"} {
		b.header = http.Header{name: {values}}
		if b.status() == nil {
			t.Errorf("%s: %s was served", name, values)
		}
	}
	b.header = http.Header{"Origin": {"http://admin.test"}}
	if err := b.status(); err != nil {
		t.Errorf("the page itself: %v", err)
	}
	b.header = http.Header{}
	r := httptest.NewRequest(http.MethodPost, "http://admin.test"+keymasterv1connect.AdminServiceGetStatusProcedure, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "text/plain")
	if res := b.request(r); res.StatusCode == http.StatusOK {
		t.Error("a plain form was served")
	}
}

func TestTheAdminUIIsServed(t *testing.T) {
	_, open := serveAdmin(t)
	b := open("127.0.0.1:1")
	page := b.get("/")
	if body, _ := io.ReadAll(page.Body); string(body) != "page" || !strings.Contains(page.Header.Get("Content-Security-Policy"), "default-src 'none'") || page.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("page %q, %v", body, page.Header)
	}
	if a := b.get("/assets/a-1.js"); a.StatusCode != 200 || !strings.Contains(a.Header.Get("Cache-Control"), "immutable") || a.Header.Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Errorf("asset %d, %v", a.StatusCode, a.Header)
	}
	for _, path := range []string{"/assets/", "/assets/none.js", "/licenses.md", "/keymaster.v1.KeymasterService/ListAccounts", "/locales/xx.json"} {
		if code := b.get(path).StatusCode; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	for path, want := range map[string]string{"/locales/en.json": "Log out", "/locales/de.json": "Abmelden", "/locales/art-x-ang.json": "Gā ūt"} {
		res := b.get(path)
		var texts map[string]string
		if err := json.NewDecoder(res.Body).Decode(&texts); err != nil || texts["admin.logout"] != want {
			t.Errorf("%s: %q, %v", path, texts["admin.logout"], err)
		}
		b.header.Set("If-None-Match", res.Header.Get("ETag"))
		if code := b.get(path).StatusCode; code != http.StatusNotModified {
			t.Errorf("%s again: %d", path, code)
		}
		b.header = http.Header{}
	}
}

func TestTheAdminUIEndsSessionsAndLocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, open := serveAdmin(t)
		phone := f.login()
		if _, err := phone.LeaseRecord(t.Context(), api.Record{Kind: api.TagRecord, Name: "web"}); err != nil {
			t.Fatal(err)
		}
		b := open("127.0.0.1:1")
		if err := b.login(withPassword(strong)); err != nil {
			t.Fatal(err)
		}
		calls := b.calls()
		locks, err := calls.ListLocks(t.Context(), &pb.ListLocksRequest{})
		if err != nil || len(locks.GetLocks()) != 1 {
			t.Fatal(locks, err)
		}
		sessions, err := calls.ListSessions(t.Context(), &pb.ListSessionsRequest{})
		if err != nil || len(sessions.GetSessions()) != 2 {
			t.Fatal(sessions, err)
		}
		far, own := sessions.GetSessions()[0], sessions.GetSessions()[1]
		if far.GetUser() != "phone" || far.GetDevice() != 1 || far.GetReferer() != "app" || far.GetAdmin() || !own.GetAdmin() || !own.GetOwn() {
			t.Errorf("sessions %v", sessions)
		}
		lock := locks.GetLocks()[0]
		if lock.GetSession() != far.GetId() || !strings.Contains(rpc.ToText(lock.GetWhat()).String(), "web") {
			t.Errorf("lock %v", lock)
		}
		if _, err := calls.BreakLock(t.Context(), &pb.BreakLockRequest{Id: lock.GetId()}); err != nil {
			t.Fatal(err)
		}
		if locks, err = calls.ListLocks(t.Context(), &pb.ListLocksRequest{}); err != nil || len(locks.GetLocks()) != 0 {
			t.Error("the lock stayed", locks, err)
		}
		if _, err := calls.EndSession(t.Context(), &pb.EndSessionRequest{Id: far.GetId()}); err != nil {
			t.Fatal(err)
		}
		if sessions, err = calls.ListSessions(t.Context(), &pb.ListSessionsRequest{}); err != nil || len(sessions.GetSessions()) != 1 {
			t.Error("the session stayed", sessions, err)
		}
	})
}

func TestARemovedDeviceLosesTheAdminUI(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, open := serveAdmin(t)
		f.gate.devices = append(f.gate.devices, api.Device{Id: 2, Name: "laptop"})
		phone := f.login()
		b, late := open("192.168.1.7:1"), open("192.168.1.8:1")
		if err := b.login(withCode(adminLink(t, phone))); err != nil {
			t.Fatal(err)
		}
		pending := adminLink(t, phone)
		other := open("127.0.0.1:1")
		if err := other.login(withPassword(strong)); err != nil {
			t.Fatal(err)
		}
		if _, err := other.calls().RemoveDevice(t.Context(), &pb.RemoveDeviceRequest{Id: 1}); err != nil {
			t.Fatal(err)
		}
		if err := b.status(); !errors.Is(err, api.ErrAdminLogin) {
			t.Errorf("its browser: %v", err)
		}
		if err := late.login(withCode(pending)); !errors.Is(err, api.ErrAdminLink) {
			t.Errorf("its link: %v", err)
		}
		if err := other.status(); err != nil {
			t.Errorf("another browser: %v", err)
		}
		if err := list(t, phone); !errors.Is(err, api.ErrDeviceUnknown) {
			t.Errorf("the device itself: %v", err)
		}
	})
}

func TestANewPasswordLogsOtherBrowsersOut(t *testing.T) {
	_, open := serveAdmin(t)
	b, other := open("127.0.0.1:1"), open("192.168.1.7:1")
	for _, b := range []*browser{b, other} {
		if err := b.login(withPassword(strong)); err != nil {
			t.Fatal(err)
		}
	}
	set := func() error {
		_, err := b.calls().SetServerPassword(t.Context(), &pb.SetServerPasswordRequest{Password: "another horse"})
		return sent(err)
	}
	if err := set(); !errors.Is(err, api.ErrPasswordNeeded) {
		t.Fatalf("without the old password: %v", err)
	}
	b.unlock(strong)
	if err := set(); err != nil {
		t.Fatal(err)
	}
	if err := b.status(); err != nil {
		t.Errorf("who changed it: %v", err)
	}
	if err := other.status(); !errors.Is(err, api.ErrAdminLogin) {
		t.Errorf("another: %v", err)
	}
}

func TestActivityIsAboutTheServer(t *testing.T) {
	f, open := serveAdmin(t)
	var all []api.AuditLog
	for id := 1000; id > 0; id-- {
		action := "account.create"
		if id%100 == 0 {
			action = "device.create"
		}
		all = append(all, api.AuditLog{Id: api.AuditLogId(id), Action: action})
	}
	f.core.Overwrites.ListAuditLogs = func(_ context.Context, after api.AuditLogId, limit int) ([]api.AuditLog, error) {
		from := 0
		if after != 0 {
			from = 1000 - int(after) + 1
		}
		return all[from:min(from+limit, len(all))], nil
	}
	b := open("127.0.0.1:1")
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	var got []int64
	r := &pb.ListActivityRequest{Limit: 4}
	for pages := 0; pages == 0 || r.After != 0; pages++ {
		page, err := b.calls().ListActivity(t.Context(), r)
		if err != nil || pages > 5 {
			t.Fatal(pages, err)
		}
		for _, e := range page.GetEntries() {
			got = append(got, e.GetId())
		}
		r.After = page.GetNext()
	}
	if len(got) != 10 || got[0] != 1000 || got[9] != 100 {
		t.Errorf("got %v", got)
	}
}

func TestActivityCanBeSearched(t *testing.T) {
	f, open := serveAdmin(t)
	all := []api.AuditLog{
		{Id: 7, Action: "public_key.create", Details: api.AuditLogDetails{{Key: "comment", Value: "Ada@Laptop"}}},
		{Id: 6, Action: "device.delete", Details: api.AuditLogDetails{{Key: "name", Value: "laptop"}}},
		{Id: 5, Action: "device.delete", Details: api.AuditLogDetails{{Key: "name", Value: "phone"}}},
		{Id: 4, Action: "account.update", Changes: []api.AuditChange{{Field: "host", Before: "old-laptop"}}},
		{Id: 3, Action: "account.update", Changes: []api.AuditChange{{Field: "connectorSecret", Before: "laptop", Secret: true}}},
	}
	f.core.Overwrites.ListAuditLogs = func(_ context.Context, after api.AuditLogId, limit int) ([]api.AuditLog, error) {
		if after != 0 {
			return nil, nil
		}
		return all, nil
	}
	b := open("127.0.0.1:1")
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		r    *pb.ListActivityRequest
		want []int64
	}{
		{"everything", &pb.ListActivityRequest{All: true}, []int64{7, 6, 5, 4, 3}},
		{"a word in any case, but no secret", &pb.ListActivityRequest{All: true, Terms: []*pb.ActivityTerm{{Text: "LAPTOP"}}}, []int64{7, 6, 4}},
		{"only about devices and the server", &pb.ListActivityRequest{Terms: []*pb.ActivityTerm{{Text: "laptop"}}}, []int64{6}},
		{"a word for an action", &pb.ListActivityRequest{All: true, Terms: []*pb.ActivityTerm{{Text: "entfernt", Actions: []string{"device.delete"}}}}, []int64{6, 5}},
		{"all words", &pb.ListActivityRequest{All: true, Terms: []*pb.ActivityTerm{{Text: "phone"}, {Text: "entfernt", Actions: []string{"device.delete"}}}}, []int64{5}},
		{"an empty word is in nothing", &pb.ListActivityRequest{All: true, Terms: []*pb.ActivityTerm{{}}}, nil},
	} {
		page, err := b.calls().ListActivity(t.Context(), c.r)
		if err != nil {
			t.Fatal(c.name, err)
		}
		var got []int64
		for _, e := range page.GetEntries() {
			got = append(got, e.GetId())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestASearchReadsOnlyPartOfALongLog(t *testing.T) {
	f, open := serveAdmin(t)
	read := 0
	f.core.Overwrites.ListAuditLogs = func(_ context.Context, after api.AuditLogId, limit int) ([]api.AuditLog, error) {
		if after == 0 {
			after = 1_000_001
		}
		page := make([]api.AuditLog, limit)
		for i := range page {
			page[i] = api.AuditLog{Id: after - api.AuditLogId(i) - 1, Action: "device.create"}
		}
		read += limit
		return page, nil
	}
	b := open("127.0.0.1:1")
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	page, err := b.calls().ListActivity(t.Context(), &pb.ListActivityRequest{Terms: []*pb.ActivityTerm{{Text: "nowhere"}}})
	if err != nil || len(page.GetEntries()) != 0 || read > 10_000 || page.GetNext() != int64(1_000_001-read) {
		t.Errorf("read %d: %v %v", read, page.GetNext(), err)
	}
}

func TestActivityOfOneDevice(t *testing.T) {
	f, open := serveAdmin(t)
	f.core.Overwrites.ListDeviceAuditLogs = func(_ context.Context, id api.DeviceId, after api.AuditLogId, limit int) ([]api.AuditLog, error) {
		if id != 7 {
			t.Errorf("asked for %d", id)
		}
		all := []api.AuditLog{{Id: 3, Action: "account.create"}, {Id: 2, Action: "rule.create"}, {Id: 1, Action: "tag.update"}}
		if after != 0 {
			all = all[3-int(after)+1:]
		}
		return all[:min(limit, len(all))], nil
	}
	b := open("127.0.0.1:1")
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	first, err := b.calls().ListActivity(t.Context(), &pb.ListActivityRequest{Limit: 2, Device: 7})
	if err != nil || len(first.GetEntries()) != 2 || first.GetNext() != 2 {
		t.Fatal(first, err)
	}
	rest, err := b.calls().ListActivity(t.Context(), &pb.ListActivityRequest{Limit: 2, Device: 7, After: first.GetNext()})
	if err != nil || len(rest.GetEntries()) != 1 || rest.GetNext() != 0 {
		t.Error(rest, err)
	}
}

func TestTheStatusWarns(t *testing.T) {
	f := serveFar(t, server.Remote{})
	f.gate.password = strong
	f.core.Overwrites.ServerFingerprint = func(context.Context) (string, error) { return f.fingerprint(), nil }
	f.core.Overwrites.ListDevices = func(context.Context) ([]api.Device, error) {
		return []api.Device{{Id: 1, Name: "laptop"}, {Id: 2, Name: "phone", Locked: true}, {Id: 3, Name: "old", Locked: true, Removed: true}}, nil
	}
	handler, err := f.api.Admin(server.Admin{Gate: f.gate, NotEncrypted: true, Name: "homelab", Database: server.Database{Container: true}, Files: fstest.MapFS{"index.html": {Data: []byte("page")}}})
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, handler: handler, from: "127.0.0.1:1"}
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	check := func(want ...string) {
		t.Helper()
		status, err := b.calls().GetStatus(t.Context(), &pb.GetStatusRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if status.GetName() != "homelab" || !status.GetContainer() {
			t.Errorf("name %q, container %v", status.GetName(), status.GetContainer())
		}
		var got []string
		for _, w := range status.GetWarnings() {
			got = append(got, strings.TrimPrefix(w.GetKind().String(), "WARNING_KIND_")+w.GetDevice())
		}
		if status.GetDevices() != 2 || !slices.Equal(got, want) {
			t.Errorf("%d devices, warnings %v, want %v", status.GetDevices(), got, want)
		}
	}
	check("NOT_ENCRYPTED", "DEVICE_LOCKEDphone")
	f.gate.mu.Lock()
	f.gate.password = ""
	f.gate.mu.Unlock()
	check("NO_PASSWORD", "NOT_ENCRYPTED", "DEVICE_LOCKEDphone")
}

var _ client.AdminLinker = (*remote.Client)(nil)
