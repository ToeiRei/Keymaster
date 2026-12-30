// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/client/remote"
	"github.com/toeirei/keymaster/v2/core/guard"
	"github.com/toeirei/keymaster/v2/server"
	"golang.org/x/crypto/ssh"
	"google.golang.org/protobuf/proto"
)

// gate knows the devices of a server in memory.
type gate struct {
	mu             sync.Mutex
	key            ed25519.PrivateKey
	devices        []api.Device
	password       string
	failed         int
	seen           string
	tries          int // passwords for the admin UI
	passwordLogins int
	passkeyChanges []bool
	// passkeyFailures counts refused passkey sign-ins.
	passkeyFailures int
	admin           api.Actor // the last who came there
}

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func newSigner(t *testing.T, key ed25519.PrivateKey) ssh.Signer {
	t.Helper()
	s, err := ssh.NewSignerFromSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (g *gate) ServerKey(context.Context) (ed25519.PrivateKey, error) { return g.key, nil }
func (g *gate) FindDevice(_ context.Context, key []byte) (api.Device, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, d := range g.devices {
		if d.PublicKey == string(key) && !d.Removed {
			if d.Locked {
				return d, api.ErrDeviceLocked
			}
			return d, nil
		}
	}
	return api.Device{}, api.ErrDeviceUnknown
}
func (g *gate) DeviceSeen(_ context.Context, _ api.DeviceId, address string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.seen = address
	return nil
}
func (g *gate) HasServerPassword(context.Context) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.password != "", nil
}
func (g *gate) CheckServerPassword(_ context.Context, id api.DeviceId, password string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if password == g.password {
		g.failed = 0
		return nil
	}
	if g.failed++; g.failed >= api.MaxUnlockAttempts {
		g.devices[id-1].Locked = true
		return api.ErrDeviceLocked
	}
	return api.ErrPasswordWrong
}

// far is a server for paired devices; it has one, with the key phone.
type far struct {
	*served
	gate  *gate
	core  *mock.Client
	phone ssh.Signer
	// from is the address the next connections come from, and forwarded what
	// they claim.
	from, forwarded string
	mu              sync.Mutex
	exports         []api.Actor
}

func serveFar(t *testing.T, rules server.Remote) *far {
	t.Helper()
	f := &far{gate: &gate{key: newKey(t), password: "secret"}, phone: newSigner(t, newKey(t)), from: "100.64.0.7:1234"}
	f.gate.devices = []api.Device{{Id: 1, Name: "phone", PublicKey: string(f.phone.PublicKey().Marshal())}}
	f.core = &mock.Client{}
	f.core.Overwrites.ListAccounts = func(context.Context) ([]api.Account, error) { return nil, nil }
	f.core.Overwrites.ListDevices = func(context.Context) ([]api.Device, error) {
		f.gate.mu.Lock()
		defer f.gate.mu.Unlock()
		return slices.Clone(f.gate.devices), nil
	}
	f.core.Overwrites.RemoveDevice = func(_ context.Context, id api.DeviceId) error {
		f.gate.mu.Lock()
		defer f.gate.mu.Unlock()
		f.gate.devices[id-1].Removed = true
		return nil
	}
	f.core.Overwrites.SetServerPassword = func(_ context.Context, password string) error {
		f.gate.mu.Lock()
		defer f.gate.mu.Unlock()
		f.gate.password = password
		return nil
	}
	f.core.Overwrites.ExportData = func(ctx context.Context, w io.Writer, _ api.ExportOptions) error {
		actor, _ := api.ActorOf(ctx)
		f.mu.Lock()
		f.exports = append(f.exports, actor)
		f.mu.Unlock()
		_, err := w.Write([]byte("backup"))
		return err
	}
	f.served = &served{t: t, net: newNetwork(), api: server.New(guard.Wrap(f.core), server.Options{})}
	rules.Gate = f.gate
	handler, err := f.api.Remote(t.Context(), rules)
	if err != nil {
		t.Fatal(err)
	}
	f.http = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = f.from
		if f.forwarded != "" {
			r.Header.Set("X-Forwarded-For", f.forwarded)
		}
		handler.ServeHTTP(w, r)
	})}
	go func() { _ = f.http.Serve(f.net) }()
	t.Cleanup(f.stop)
	return f
}

func (f *far) fingerprint() string {
	return ssh.FingerprintSHA256(newSigner(f.t, f.gate.key).PublicKey())
}

func (f *far) dial(device ssh.Signer, fingerprint string, through func(http.RoundTripper) http.RoundTripper) (*remote.Client, error) {
	transport := &http.Transport{DialContext: f.net.dial}
	f.t.Cleanup(transport.CloseIdleConnections)
	web := &http.Client{Transport: transport}
	if through != nil {
		web.Transport = through(transport)
	}
	c, err := remote.Dial(f.t.Context(), "http://localhost", remote.Options{Referer: "app", HTTP: web, Login: &remote.Login{Device: device, Server: fingerprint}})
	if err == nil {
		f.t.Cleanup(func() { _ = c.Close(context.Background()) })
	}
	return c, err
}

func (f *far) login() *remote.Client {
	f.t.Helper()
	c, err := f.dial(f.phone, f.fingerprint(), nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func export(t *testing.T, c client.Client) error {
	var b bytes.Buffer
	err := c.ExportData(t.Context(), &b, api.ExportOptions{})
	if err == nil && b.String() != "backup" {
		t.Errorf("got %q", b.String())
	}
	return err
}

func list(t *testing.T, c client.Client) error {
	_, err := c.ListAccounts(t.Context())
	return err
}

func answers(passwords ...string) (client.AskPassword, *int) {
	asked := new(int)
	return func(_ context.Context, wrong error) (string, error) {
		if *asked++; *asked > len(passwords) {
			return "", client.ErrPasswordNeeded
		}
		if (*asked > 1) != errors.Is(wrong, client.ErrPasswordWrong) {
			return "", errors.New("asked without the reason")
		}
		return passwords[*asked-1], nil
	}, asked
}

func TestOnlyPairedDevicesLogIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		if err := list(t, f.login()); err != nil {
			t.Fatal(err)
		}
		if f.gate.seen != "100.64.0.7" {
			t.Errorf("seen from %q", f.gate.seen)
		}
		if _, err := f.dial(newSigner(t, newKey(t)), f.fingerprint(), nil); !errors.Is(err, api.ErrDeviceUnknown) {
			t.Errorf("an unpaired device: %v", err)
		}
		if _, err := f.dial(f.phone, "SHA256:other", nil); !errors.Is(err, remote.ErrServerChanged) {
			t.Errorf("another server: %v", err)
		}
		if _, err := remote.Dial(t.Context(), "http://localhost", remote.Options{HTTP: &http.Client{Transport: &http.Transport{DialContext: f.net.dial, DisableKeepAlives: true}}}); !errors.Is(err, api.ErrLoginNeeded) {
			t.Errorf("without a login: %v", err)
		}
	})
}

// pretender claims a key it does not have.
type pretender struct {
	ssh.Signer
	claimed ssh.PublicKey
}

func (p pretender) PublicKey() ssh.PublicKey { return p.claimed }

func TestBothSidesProveTheirKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		if _, err := f.dial(pretender{newSigner(t, newKey(t)), f.phone.PublicKey()}, f.fingerprint(), nil); !errors.Is(err, api.ErrLoginInvalid) {
			t.Errorf("the key of another device: %v", err)
		}
		// someone in between hands out a session of their own
		swap := func(next http.RoundTripper) http.RoundTripper {
			return tripper(func(r *http.Request) (*http.Response, error) {
				login := strings.HasSuffix(r.URL.Path, "/Login")
				if login {
					r.Header.Set("Accept-Encoding", "identity")
				}
				res, err := next.RoundTrip(r)
				if err != nil || !login {
					return res, err
				}
				raw, _ := io.ReadAll(res.Body)
				var answer pb.LoginResponse
				if err := proto.Unmarshal(raw, &answer); err != nil || answer.GetSession() == "" {
					t.Errorf("answer to the login: %v", err)
				}
				answer.Session = "mine"
				raw, _ = proto.Marshal(&answer)
				res.Body, res.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))
				res.Header.Del("Content-Length")
				return res, nil
			})
		}
		if _, err := f.dial(f.phone, f.fingerprint(), swap); !errors.Is(err, remote.ErrServerChanged) {
			t.Errorf("a session the server did not sign: %v", err)
		}
	})
}

type tripper func(*http.Request) (*http.Response, error)

func (f tripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// post sends a request again, as someone who recorded it.
func (f *far) post(path, session string, body []byte) int {
	f.t.Helper()
	transport := &http.Transport{DialContext: f.net.dial, DisableKeepAlives: true}
	r, _ := http.NewRequest(http.MethodPost, "http://localhost"+path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/proto")
	r.Header.Set(rpc.SessionHeader, session)
	res, err := transport.RoundTrip(r)
	if err != nil {
		f.t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

func TestALoginWorksOnceAndSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		var path string
		var recorded []byte
		var delay time.Duration
		record := func(next http.RoundTripper) http.RoundTripper {
			return tripper(func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/Login") {
					time.Sleep(delay)
					path = r.URL.Path
					recorded, _ = io.ReadAll(r.Body)
					r.Body = io.NopCloser(bytes.NewReader(recorded))
				}
				return next.RoundTrip(r)
			})
		}
		if _, err := f.dial(f.phone, f.fingerprint(), record); err != nil {
			t.Fatal(err)
		}
		if code := f.post(path, "", recorded); code != http.StatusUnauthorized {
			t.Errorf("a replayed login got %d", code)
		}
		delay = 2 * time.Minute
		if _, err := f.dial(f.phone, f.fingerprint(), record); !errors.Is(err, api.ErrLoginInvalid) {
			t.Errorf("a late login: %v", err)
		}
		// what the device signed for one server is worth nothing at another
		other := serveFar(t, server.Remote{})
		other.gate.devices = f.gate.devices
		if code := other.post(path, "", recorded); code != http.StatusUnauthorized {
			t.Errorf("another server took the login: %d", code)
		}
	})
}

func TestSessionsEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		var session, path string
		c, err := f.dial(f.phone, f.fingerprint(), func(next http.RoundTripper) http.RoundTripper {
			return tripper(func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/ListAccounts") {
					session, path = r.Header.Get(rpc.SessionHeader), r.URL.Path
				}
				return next.RoundTrip(r)
			})
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = list(t, c)
		if code := f.post(path, session, nil); code != http.StatusOK {
			t.Fatalf("the session got %d", code)
		}
		if err := c.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
		if code := f.post(path, session, nil); code != http.StatusUnauthorized {
			t.Errorf("a closed session got %d", code)
		}
	})
}

func TestCriticalCallsNeedThePassword(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		c := f.login()
		if err := export(t, c); !errors.Is(err, api.ErrPasswordNeeded) {
			t.Fatalf("without asking: %v", err)
		}
		ask, asked := answers("wrong", "secret")
		client.OnPassword(c, ask)
		if err := export(t, c); err != nil || *asked != 2 {
			t.Fatalf("asked %d times: %v", *asked, err)
		}
		time.Sleep(14 * time.Minute)
		if err := export(t, c); err != nil {
			t.Fatalf("after 14 minutes: %v", err)
		}
		time.Sleep(14 * time.Minute)
		if err := export(t, c); err != nil {
			t.Fatalf("each call starts the time again: %v", err)
		}
		time.Sleep(16 * time.Minute)
		if err := export(t, c); !errors.Is(err, api.ErrPasswordNeeded) || *asked != 3 {
			t.Fatalf("after 16 minutes: %v", err)
		}
		if f.exports[0] != (api.Actor{User: "phone", Host: "100.64.0.7", Referer: "app", Device: 1}) {
			t.Errorf("the actor is %+v", f.exports[0])
		}
		if len(f.exports) != 3 {
			t.Errorf("%d exports", len(f.exports))
		}
		// one device's password is not another session's
		if err := export(t, f.login()); !errors.Is(err, api.ErrPasswordNeeded) {
			t.Errorf("another session: %v", err)
		}
	})
}

func TestCallsAskForThePasswordTogether(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		c := f.login()
		ask, asked := answers("secret")
		client.OnPassword(c, func(ctx context.Context, wrong error) (string, error) {
			time.Sleep(time.Second)
			return ask(ctx, wrong)
		})
		var all sync.WaitGroup
		for range 5 {
			all.Go(func() {
				if err := export(t, c); err != nil && !errors.Is(err, api.ErrBusy) {
					t.Error(err)
				}
			})
		}
		all.Wait()
		if *asked != 1 {
			t.Errorf("asked %d times", *asked)
		}
	})
}

func TestWrongPasswordsTakeLongerAndLock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		c := f.login()
		client.OnPassword(c, func(context.Context, error) (string, error) { return "guess", nil })
		start := time.Now()
		if err := export(t, c); !errors.Is(err, api.ErrDeviceLocked) {
			t.Fatalf("guessing ended with %v", err)
		}
		if took := time.Since(start); took < 2*time.Minute {
			t.Errorf("ten guesses took %s", took)
		}
		synctest.Wait()
		if err := list(t, c); !errors.Is(err, api.ErrDeviceLocked) {
			t.Errorf("a locked device: %v", err)
		}
	})
}

func TestWithoutAPasswordCriticalCallsAreRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		f.gate.password = ""
		c := f.login()
		ask, asked := answers("secret")
		client.OnPassword(c, ask)
		if err := export(t, c); !errors.Is(err, api.ErrNoPassword) || *asked != 0 {
			t.Errorf("asked %d times: %v", *asked, err)
		}
		if err := c.SetServerPassword(t.Context(), "mine now"); !errors.Is(err, api.ErrNoPassword) {
			t.Errorf("setting one: %v", err)
		}
	})
}

func TestANewPasswordLocksAllSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{})
		c := f.login()
		ask, _ := answers("secret")
		client.OnPassword(c, ask)
		if err := export(t, c); err != nil {
			t.Fatal(err)
		}
		if err := c.SetServerPassword(t.Context(), "another"); err != nil {
			t.Fatal(err)
		}
		if err := export(t, c); !errors.Is(err, api.ErrPasswordNeeded) {
			t.Errorf("after the change: %v", err)
		}
	})
}

func TestTheSecondFactorCanBeOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{NoSecondFactor: true})
		if err := export(t, f.login()); err != nil {
			t.Error(err)
		}
		if _, err := f.dial(newSigner(t, newKey(t)), f.fingerprint(), nil); !errors.Is(err, api.ErrDeviceUnknown) {
			t.Errorf("an unpaired device: %v", err)
		}
	})
}

func TestTrustedNetworks(t *testing.T) {
	lan, proxy := []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")}, []netip.Prefix{netip.MustParsePrefix("192.168.1.2/32"), netip.MustParsePrefix("fd00::/8")}
	for name, c := range map[string]struct {
		from, forwarded, address string
		trusted                  bool
	}{
		"at home":                     {"192.168.1.9:1", "", "192.168.1.9", true},
		"IPv4 in IPv6":                {"[::ffff:192.168.1.9]:1", "", "192.168.1.9", true},
		"elsewhere":                   {"100.64.0.7:1", "", "100.64.0.7", false},
		"a claim from elsewhere":      {"100.64.0.7:1", "192.168.1.9", "100.64.0.7", false},
		"the proxy itself":            {"192.168.1.2:1", "", "192.168.1.2", false},
		"home through the proxy":      {"192.168.1.2:1", "192.168.1.9", "192.168.1.9", true},
		"elsewhere through the proxy": {"192.168.1.2:1", "100.64.0.7", "100.64.0.7", false},
		"a claim through the proxy":   {"192.168.1.2:1", "192.168.1.9, 100.64.0.7", "100.64.0.7", false},
		"two proxies":                 {"192.168.1.2:1", "192.168.1.9, fd00::1", "192.168.1.9", true},
		"proxies only":                {"192.168.1.2:1", "fd00::1", "fd00::1", false},
		"with ports":                  {"192.168.1.2:1", "192.168.1.9:4711", "192.168.1.9", true},
		"nonsense through the proxy":  {"192.168.1.2:1", "192.168.1.9, unknown", "192.168.1.2", false},
		"nonsense from the peer":      {"@", "192.168.1.9", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := serveFar(t, server.Remote{TrustedNetworks: lan, TrustedProxies: proxy})
				f.from, f.forwarded = c.from, c.forwarded
				err := export(t, f.login())
				if c.trusted != (err == nil) || !c.trusted && !errors.Is(err, api.ErrPasswordNeeded) {
					t.Errorf("got %v", err)
				}
				if f.gate.seen != c.address {
					t.Errorf("seen from %q", f.gate.seen)
				}
				if c.trusted && (!f.exports[0].Trusted || f.exports[0].Host != c.address) {
					t.Errorf("the actor is %+v", f.exports[0])
				}
				if _, err := f.dial(newSigner(t, newKey(t)), f.fingerprint(), nil); !errors.Is(err, api.ErrDeviceUnknown) {
					t.Errorf("an unpaired device: %v", err)
				}
			})
		})
	}
}

func TestARemovedDeviceIsCutOffAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{NoSecondFactor: true})
		admin := newSigner(t, newKey(t))
		f.gate.devices = append(f.gate.devices, api.Device{Id: 2, Name: "admin", PublicKey: string(admin.PublicKey().Marshal())})
		stopped := make(chan struct{})
		f.core.Overwrites.MaintainDatabase = func(ctx context.Context) error {
			<-ctx.Done()
			close(stopped)
			return ctx.Err()
		}
		phone := f.login()
		running := make(chan error, 1)
		go func() { running <- phone.MaintainDatabase(t.Context()) }()
		synctest.Wait()
		a, err := f.dial(admin, f.fingerprint(), nil)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if err := a.RemoveDevice(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		select {
		case <-stopped:
		default:
			t.Error("its operation still runs")
		}
		if time.Since(start) > time.Second {
			t.Errorf("it took %s", time.Since(start))
		}
		if <-running == nil {
			t.Error("its operation succeeded")
		}
		if err := list(t, phone); !errors.Is(err, api.ErrDeviceUnknown) {
			t.Errorf("the next call: %v", err)
		}
		// a device may remove itself
		if err := a.RemoveDevice(t.Context(), 2); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if err := list(t, a); !errors.Is(err, api.ErrDeviceUnknown) {
			t.Errorf("after removing itself: %v", err)
		}
	})
}

// A quiet operation outlives the time a request may take to arrive.
func TestLongOperationsFromElsewhere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := serveFar(t, server.Remote{NoSecondFactor: true})
		f.core.Overwrites.MaintainDatabase = func(ctx context.Context) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(10 * time.Minute):
				return nil
			}
		}
		if err := f.login().MaintainDatabase(t.Context()); err != nil {
			t.Error(err)
		}
	})
}

func TestServersInTheClearAreLocal(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://keys.example.net/keymaster/": true, "http://127.0.0.1:8080": true, "http://[::1]:80": true, "http://localhost": true,
		"http://keys.example.net": false, "http://192.168.1.2": false, "http://localhost.example.net": false, "http://127.0.0.1@evil.example": false,
		"keys.example.net": false, "ftp://localhost": false, "https://user:pw@host": false, "": false, "https://": false,
	} {
		if _, err := remote.CheckURL(address); (err == nil) != ok {
			t.Errorf("%q: %v", address, err)
		}
	}
}

// listenTLS serves f on a real port with the certificate get returns.
func (f *far) listenTLS(t *testing.T, get func(*tls.ClientHelloInfo) (*tls.Certificate, error)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	web := &http.Server{Handler: f.http.Handler, TLSConfig: &tls.Config{GetCertificate: get, MinVersion: tls.VersionTLS12}}
	go func() { _ = web.ServeTLS(l, "", "") }()
	t.Cleanup(func() { _ = web.Close() })
	return "https://" + l.Addr().String()
}

func TestTheCertificateIsThePinnedIdentity(t *testing.T) {
	f := serveFar(t, server.Remote{})
	of := func(key ed25519.PrivateKey) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		c, err := server.Certificate(key)
		if err != nil {
			t.Fatal(err)
		}
		return func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &c, nil }
	}
	address := f.listenTLS(t, of(f.gate.key))
	if got, err := remote.Inspect(t.Context(), address); err != nil || got != f.fingerprint() {
		t.Fatalf("inspected %q, %v", got, err)
	}
	login := func(address, fingerprint string) error {
		c, err := remote.Dial(t.Context(), address, remote.Options{Login: &remote.Login{Device: f.phone, Server: fingerprint}})
		if err != nil {
			return err
		}
		defer func() { _ = c.Close(context.Background()) }()
		return list(t, c)
	}
	if err := login(address, f.fingerprint()); err != nil {
		t.Fatal(err)
	}
	if err := login(address, "SHA256:other"); !errors.Is(err, remote.ErrServerChanged) {
		t.Errorf("a certificate that is not pinned: %v", err)
	}
	// someone in between passes the login on, but has another certificate
	between := f.listenTLS(t, of(newKey(t)))
	if err := login(between, f.fingerprint()); !errors.Is(err, remote.ErrServerChanged) {
		t.Errorf("someone in between: %v", err)
	}
	if got, err := remote.Inspect(t.Context(), between); !errors.Is(err, remote.ErrServerChanged) {
		t.Errorf("inspected %q, %v", got, err)
	}
	// nor does an ordinary certificate that no CA vouches for
	ordinary, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, ordinary.Public(), ordinary)
	if err != nil {
		t.Fatal(err)
	}
	unknown := f.listenTLS(t, func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: ordinary}, nil
	})
	if err := login(unknown, f.fingerprint()); err == nil {
		t.Error("logged in although nobody vouches for the certificate")
	}
	if got, err := remote.Inspect(t.Context(), unknown); err == nil {
		t.Errorf("inspected %q although nobody vouches for the certificate", got)
	}
}

func TestRenewedCertificatesAreReadAgain(t *testing.T) {
	cert, key := filepath.Join(t.TempDir(), "cert.pem"), filepath.Join(t.TempDir(), "key.pem")
	write := func(k ed25519.PrivateKey, certFile, keyFile string) {
		t.Helper()
		c, err := server.Certificate(k)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		for name, block := range map[string]*pem.Block{certFile: {Type: "CERTIFICATE", Bytes: c.Certificate[0]}, keyFile: {Type: "PRIVATE KEY", Bytes: der}} {
			if name != "" {
				if err := os.WriteFile(name, pem.EncodeToMemory(block), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if _, err := server.CertificateFiles(cert, key); err == nil {
		t.Fatal("missing files are good")
	}
	first, second := newKey(t), newKey(t)
	write(first, cert, key)
	files, err := server.CertificateFiles(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	served := func() ed25519.PublicKey {
		t.Helper()
		server.CheckNow(files)
		c, err := files.Get(nil)
		if err != nil {
			t.Fatal(err)
		}
		leaf, err := x509.ParseCertificate(c.Certificate[0])
		if err != nil {
			t.Fatal(err)
		}
		return leaf.PublicKey.(ed25519.PublicKey)
	}
	later := time.Now().Add(time.Minute)
	write(second, cert, "")
	_ = os.Chtimes(cert, later, later)
	if !served().Equal(first.Public()) {
		t.Error("half a renewal was used")
	}
	write(second, "", key)
	_ = os.Chtimes(key, later, later)
	if !served().Equal(second.Public()) {
		t.Error("the renewed certificate was not used")
	}
}

// A new key found on a host is access handed out if a rule gives all keys.
func TestImportingAKeyThatSpreadsNeedsThePassword(t *testing.T) {
	known, fresh := api.PublicKey{Algorithm: "ssh-ed25519", Data: "K"}, api.PublicKey{Algorithm: "ssh-ed25519", Data: "N"}
	all, one := []api.Rule{{AccountTag: "lab"}}, []api.Rule{{PublicKeyId: 1, AccountTag: "lab"}}
	for name, c := range map[string]struct {
		rules    []api.Rule
		selected []int
		remote   server.Remote
		asks     bool
		trusted  bool
	}{
		"a new key and a rule for all keys": {all, []int{0, 1}, server.Remote{}, true, false},
		"a known key":                       {all, []int{0}, server.Remote{}, false, false},
		"no key":                            {all, nil, server.Remote{}, false, false},
		"no rule for all keys":              {one, []int{0, 1}, server.Remote{}, false, false},
		"no second factor":                  {all, []int{1}, server.Remote{NoSecondFactor: true}, false, false},
		"a trusted network":                 {all, []int{1}, server.Remote{TrustedNetworks: []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")}}, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := serveFar(t, c.remote)
				var added []api.Actor
				f.core.Overwrites.InspectHost = func(context.Context, api.UserRequester, chan<- api.ProgressAccount, string, string, int, string, *api.BootstrapCredentials) (api.HostInspection, error) {
					return api.HostInspection{Id: 7, Keys: []api.PublicKey{known, fresh}}, nil
				}
				f.core.Overwrites.CancelOnboarding = func(context.Context, api.OnboardingId) {}
				f.core.Overwrites.ListPublicKeys = func(context.Context) ([]api.PublicKey, error) { return []api.PublicKey{known}, nil }
				f.core.Overwrites.ListRules = func(context.Context, bool) ([]api.Rule, error) { return c.rules, nil }
				f.core.Overwrites.OnboardAccount = func(ctx context.Context, _ chan<- api.ProgressAccount, _ api.OnboardingId, _ string, _ []string, _ []int) (api.Account, error) {
					actor, _ := api.ActorOf(ctx)
					added = append(added, actor)
					return api.Account{Id: 3}, nil
				}
				phone := f.login()
				in, err := phone.InspectHost(t.Context(), nil, make(chan api.ProgressAccount, 9), "ssh", "h", 22, "root", &api.BootstrapCredentials{})
				if err != nil {
					t.Fatal(err)
				}
				onboard := func() error {
					_, err := phone.OnboardAccount(t.Context(), make(chan api.ProgressAccount, 9), in.Id, "", nil, c.selected)
					return err
				}
				if c.asks {
					if err := onboard(); !errors.Is(err, api.ErrPasswordNeeded) || len(added) != 0 {
						t.Fatalf("without the password: %v, added %d", err, len(added))
					}
				}
				ask, asked := answers("secret")
				client.OnPassword(phone, ask)
				if err := onboard(); err != nil || len(added) != 1 {
					t.Fatalf("added %d: %v", len(added), err)
				}
				if (*asked == 1) != c.asks || added[0].Trusted != c.trusted {
					t.Errorf("asked %d times, actor %+v", *asked, added[0])
				}
			})
		})
	}
}
