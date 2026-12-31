// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package server_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1/keymasterv1connect"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/client/remote"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/core/guard"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/server"
)

// network is an in-memory one, so that tests can run on synctest's clock.
type network struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func newNetwork() *network { return &network{conns: make(chan net.Conn), done: make(chan struct{})} }

func (n *network) Accept() (net.Conn, error) {
	select {
	case c := <-n.conns:
		return c, nil
	case <-n.done:
		return nil, net.ErrClosed
	}
}
func (n *network) Close() error   { n.once.Do(func() { close(n.done) }); return nil }
func (n *network) Addr() net.Addr { return &net.TCPAddr{} }

func (n *network) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	here, there := net.Pipe()
	select {
	case n.conns <- there:
		return here, nil
	case <-n.done:
		return nil, errors.New("connection refused")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// served is a server on its own network.
type served struct {
	t    *testing.T
	net  *network
	api  *server.Server
	http *http.Server
}

func serve(t *testing.T, core *mock.Client) *served {
	t.Helper()
	s := &served{t: t}
	s.start(core)
	t.Cleanup(func() { s.stop() })
	return s
}

func (s *served) start(core *mock.Client) {
	s.net = newNetwork()
	s.api = server.New(guard.Wrap(core), server.Options{Actor: func(r *http.Request) api.Actor {
		return api.Actor{User: "user", Host: "pc"}
	}})
	s.http = &http.Server{Handler: s.api}
	go func() { _ = s.http.Serve(s.net) }()
}

func (s *served) stop() {
	s.api.Close()
	_ = s.http.Close()
}

// connect is a frontend called name.
func (s *served) connect(name string, options remote.Options) *remote.Client {
	s.t.Helper()
	transport := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return s.net.dial(ctx, network, addr)
	}}
	options.Referer = name
	if options.HTTP == nil {
		options.HTTP = &http.Client{Transport: transport}
	}
	c, err := remote.Dial(s.t.Context(), "http://keymaster", options)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() {
		_ = c.Close(context.Background())
		transport.CloseIdleConnections()
	})
	return c
}

// mobile is a frontend whose calls get lost once offline is set, while the
// connections it has stay open.
func (s *served) mobile(name string) (c *remote.Client, offline *atomic.Bool) {
	offline = new(atomic.Bool)
	transport := &http.Transport{DialContext: s.net.dial}
	s.t.Cleanup(transport.CloseIdleConnections)
	return s.connect(name, remote.Options{HTTP: roundTripper(func(r *http.Request) (*http.Response, error) {
		if offline.Load() {
			return nil, errors.New("no route")
		}
		return transport.RoundTrip(r)
	})}), offline
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) Do(r *http.Request) (*http.Response, error) { return f(r) }

var account = api.Record{Kind: api.AccountRecord, Id: 1}

func editor(core *mock.Client) {
	core.Overwrites.EditAccount = func(_ context.Context, id api.AccountId, _ api.AccountData) (api.Account, error) {
		return api.Account{Id: id}, nil
	}
}

func edit(t *testing.T, c api.Service) error {
	_, err := c.EditAccount(t.Context(), 1, api.AccountData{})
	return err
}

func TestAnEditorKeepsOthersOutUntilItIsGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		core := &mock.Client{}
		editor(core)
		s := serve(t, core)
		tui, gui := s.connect("tui", remote.Options{}), s.connect("gui", remote.Options{})
		if _, err := tui.LeaseRecord(t.Context(), account); err != nil {
			t.Fatal(err)
		}
		err := edit(t, gui)
		if !errors.Is(err, api.ErrBusy) || !strings.Contains(err.Error(), "user@pc (tui)") {
			t.Errorf("another frontend's edit: %v", err)
		}
		if err := edit(t, tui); err != nil {
			t.Errorf("its own edit: %v", err)
		}
		if err := tui.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := edit(t, gui); err != nil {
			t.Errorf("after it closed: %v", err)
		}
	})
}

// block is an operation that runs until its context is done.
func block(core *mock.Client, stopped *atomic.Int32) {
	core.Overwrites.DeployAccount = func(ctx context.Context, _ api.UserRequester, p chan<- api.ProgressAccount, _ api.AccountId) error {
		p <- api.ProgressAccount{Progress: 0.5, Status: i18n.Text("all")}
		<-ctx.Done()
		stopped.Add(1)
		return ctx.Err()
	}
}

func deploy(ctx context.Context, c api.Service, progress func(api.ProgressAccount)) error {
	p := make(chan api.ProgressAccount)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for x := range p {
			if progress != nil {
				progress(x)
			}
		}
	}()
	defer func() { close(p); <-drained }()
	return c.DeployAccount(ctx, nil, p, 1)
}

func TestAnOperationLastsWhileItsClientDoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		core := &mock.Client{}
		editor(core)
		var stopped atomic.Int32
		block(core, &stopped)
		s := serve(t, core)
		phone, offline := s.mobile("phone")
		gui := s.connect("gui", remote.Options{})
		result := make(chan error, 1)
		go func() { result <- deploy(t.Context(), phone, nil) }()

		// longer than every timeout: heartbeats keep it going
		time.Sleep(20 * time.Minute)
		if stopped.Load() != 0 {
			t.Fatal("a quiet operation was stopped")
		}
		if err := edit(t, gui); !errors.Is(err, api.ErrBusy) || !strings.Contains(err.Error(), "(phone)") {
			t.Errorf("an edit during the deploy: %v", err)
		}

		// the phone cannot call anymore, though its connection looks alive
		offline.Store(true)
		time.Sleep(api.LeaseTTL + time.Second)
		if stopped.Load() != 1 {
			t.Fatal("the operation of a vanished client goes on")
		}
		if err := edit(t, gui); err != nil {
			t.Errorf("after the client vanished: %v", err)
		}
		if err := <-result; err == nil {
			t.Error("the vanished client saw success")
		}
	})
}

func TestCancellingWaitsForWhatTheServerMakesOfIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		core := &mock.Client{Overwrites: mock.ClientOverwrites{
			DeployAccount: func(ctx context.Context, _ api.UserRequester, p chan<- api.ProgressAccount, _ api.AccountId) error {
				<-ctx.Done()
				time.Sleep(10 * time.Second) // puts the host in order
				p <- api.ProgressAccount{Progress: 1, Status: i18n.RawText("restored")}
				return i18n.WrapError(ctx.Err(), "errors.client.rotate_store")
			},
		}}
		c := serve(t, core).connect("tui", remote.Options{})
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, cancel)
		last := ""
		err := deploy(ctx, c, func(p api.ProgressAccount) { last = p.Status.String() })
		if !errors.Is(err, context.Canceled) || last != "restored" {
			t.Errorf("%v after %q", err, last)
		}
	})
}

// user answers questions with what ask returns.
type user struct{ ask func(question string) int }

func (u user) RequestText(p fmt.Stringer) string { return strings.Repeat("x", u.ask(p.String())) }
func (u user) RequestChoice(q fmt.Stringer, choices []fmt.Stringer) int {
	return u.ask(q.String() + ":" + choices[1].String())
}

func TestQuestionsReachTheUserAndDoNotWaitForever(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var answers []any
		core := &mock.Client{Overwrites: mock.ClientOverwrites{
			VerifyAccount: func(_ context.Context, r api.UserRequester, _ chan<- api.ProgressAccount, _ api.AccountId) error {
				choices := []fmt.Stringer{i18n.RawText("no"), i18n.RawText("yes")}
				answers = append(answers, r.RequestChoice(i18n.RawText("trust"), choices), r.RequestText(i18n.RawText("name")),
					r.RequestChoice(i18n.RawText("out of range"), choices), r.RequestChoice(i18n.RawText("absent"), choices))
				return nil
			},
		}}
		c := serve(t, core).connect("tui", remote.Options{})
		begin := time.Now()
		err := c.VerifyAccount(t.Context(), user{func(q string) int {
			switch q {
			case "trust:yes":
				return 1
			case "name":
				return 3
			case "absent:yes":
				time.Sleep(10 * time.Minute)
				return 1
			}
			return 7
		}}, nil, 1)
		if want := []any{1, "xxx", -1, -1}; err != nil || !reflect.DeepEqual(answers, want) {
			t.Errorf("answers %v, want %v; %v", answers, want, err)
		}
		if took := time.Since(begin); took < 5*time.Minute {
			t.Errorf("the absent user got only %v", took)
		}
	})
}

type lentAgent struct{ asked []string }

func (a *lentAgent) Keys() ([][]byte, error) {
	a.asked = append(a.asked, "keys")
	return [][]byte{[]byte("K")}, nil
}
func (a *lentAgent) Sign(key, data []byte, algorithm string) ([]byte, error) {
	a.asked = append(a.asked, "sign "+string(data)+" "+algorithm)
	if string(data) == "bad" {
		return nil, errAgent
	}
	return append([]byte("signed by "), key...), nil
}

var errAgent = errors.New("agent refused")

func TestOnboardingUsesTheAgentOfTheClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var cancelled []api.OnboardingId
		core := &mock.Client{Overwrites: mock.ClientOverwrites{
			InspectHost: func(_ context.Context, _ api.UserRequester, _ chan<- api.ProgressAccount, _ string, host string, _ int, _ string, c *api.BootstrapCredentials) (api.HostInspection, error) {
				defer c.Zero()
				if !c.UseAgent {
					return api.HostInspection{}, errors.New("no agent with " + string(c.Password))
				}
				keys, err := c.Agent.Keys()
				if err != nil {
					return api.HostInspection{}, err
				}
				signature, err := c.Agent.Sign(keys[0], []byte(host), "rsa-sha2-512")
				return api.HostInspection{Id: 7, Skipped: []string{string(signature)}}, err
			},
			CancelOnboarding: func(_ context.Context, id api.OnboardingId) { cancelled = append(cancelled, id) },
			OnboardAccount: func(context.Context, chan<- api.ProgressAccount, api.OnboardingId, string, []string, []int) (api.Account, error) {
				return api.Account{}, errors.New("someone else's host was onboarded")
			},
		}}
		s := serve(t, core)
		a := &lentAgent{}
		c := s.connect("tui", remote.Options{Agent: func() connector.Agent { return a }})
		without := s.connect("gui", remote.Options{Agent: func() connector.Agent { return nil }})
		inspect := func(c *remote.Client, host string) (api.HostInspection, error) {
			credentials := &api.BootstrapCredentials{UseAgent: true, Password: []byte("pw")}
			in, err := c.InspectHost(t.Context(), nil, nil, "ssh", host, 22, "root", credentials)
			if credentials.Password != nil {
				t.Error("the password was not wiped")
			}
			return in, err
		}
		in, err := inspect(c, "good")
		if err != nil || in.Skipped[0] != "signed by K" || !slices.Equal(a.asked, []string{"keys", "sign good rsa-sha2-512"}) {
			t.Fatalf("%+v, %v, asked %q", in, err, a.asked)
		}
		if _, err := inspect(c, "bad"); !errors.Is(err, errAgent) {
			t.Errorf("the agent's own error became %v", err)
		}
		if _, err := inspect(without, "good"); err == nil || !strings.Contains(err.Error(), "no agent with pw") {
			t.Errorf("without an agent: %v", err)
		}

		// the host belongs to the session that inspected it, and goes with it
		if _, err := without.OnboardAccount(t.Context(), nil, in.Id, "", nil, nil); err == nil || err.Error() != i18n.T("errors.client.onboarding_not_found") {
			t.Errorf("onboarding a host of another session: %v", err)
		}
		without.CancelOnboarding(t.Context(), in.Id)
		if len(cancelled) != 0 {
			t.Error("another session closed the host")
		}
		if err := c.Close(t.Context()); err != nil || !slices.Equal(cancelled, []api.OnboardingId{7}) {
			t.Errorf("%v, closed %v", err, cancelled)
		}
	})
}

func TestHostOperationsBorrowTheAgentOfTheClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := serve(t, &mock.Client{Overwrites: mock.ClientOverwrites{
			DeployAccount: func(ctx context.Context, _ api.UserRequester, _ chan<- api.ProgressAccount, _ api.AccountId) error {
				keys, err := connector.AgentOf(ctx).Keys()
				if err != nil || len(keys) == 0 {
					return errors.Join(err, errors.New("no key"))
				}
				_, err = connector.AgentOf(ctx).Sign(keys[0], []byte("login"), "")
				return err
			},
		}})
		a := &lentAgent{}
		c := s.connect("tui", remote.Options{Agent: func() connector.Agent { return a }})
		if err := c.DeployAccount(t.Context(), nil, nil, 1); err != nil || !slices.Equal(a.asked, []string{"keys", "sign login "}) {
			t.Errorf("%v, asked %q", err, a.asked)
		}
		without := s.connect("gui", remote.Options{Agent: func() connector.Agent { return nil }})
		if err := without.DeployAccount(t.Context(), nil, nil, 1); err == nil || err.Error() != "no key" {
			t.Errorf("without an agent: %v", err)
		}
	})
}

func TestSessionsWaitForTheService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var open []int
		dial := func(s *server.Server) (*remote.Client, error) {
			web, net := &http.Server{Handler: s}, newNetwork()
			go func() { _ = web.Serve(net) }()
			transport := &http.Transport{DialContext: net.dial}
			t.Cleanup(func() { transport.CloseIdleConnections(); _ = web.Close() })
			return remote.Dial(t.Context(), "http://keymaster", remote.Options{HTTP: &http.Client{Transport: transport}})
		}
		s := server.Start(server.Options{Sessions: func(n int) { open = append(open, n) }})
		time.AfterFunc(time.Minute, func() { s.Ready(guard.Wrap(&mock.Client{}), nil) })
		begin := time.Now()
		c, err := dial(s)
		if err != nil || time.Since(begin) < time.Minute {
			t.Fatalf("%v after %v", err, time.Since(begin))
		}
		if s.CloseIdle() {
			t.Error("closed in use")
		}
		if err := c.Close(t.Context()); err != nil || !slices.Equal(open, []int{1, 0}) {
			t.Errorf("%v, sessions %v", err, open)
		}
		if !s.CloseIdle() || s.CloseIdle() {
			t.Error("an idle server closes once")
		}
		if _, err := dial(s); !errors.Is(err, remote.ErrUnreachable) {
			t.Errorf("a closed server: %v", err)
		}

		s = server.Start(server.Options{})
		s.Ready(nil, fmt.Errorf("%w; try later", api.ErrLocked))
		if _, err := dial(s); !errors.Is(err, api.ErrLocked) || !strings.HasSuffix(err.Error(), "try later") {
			t.Errorf("without a service: %v", err)
		}
	})
}

type failingWriter struct{ left int }

var errDiskFull = errors.New("disk full")

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.left -= len(p); w.left < 0 {
		return 0, errDiskFull
	}
	return len(p), nil
}

func TestLargeDataPassesInParts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := bytes.Repeat([]byte("0123456789abcdef"), 200_000)
		var imported []byte
		core := &mock.Client{Overwrites: mock.ClientOverwrites{
			ExportData: func(_ context.Context, w io.Writer, _ api.ExportOptions) error {
				_, err := io.Copy(w, bytes.NewReader(data))
				return err
			},
			ImportData: func(_ context.Context, r io.Reader) (err error) {
				imported, err = io.ReadAll(r)
				return err
			},
		}}
		s := serve(t, core)
		// Nginx refuses more than 1 MB by default
		inner := s.http.Handler
		s.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
			inner.ServeHTTP(w, r)
		})
		c := s.connect("cli", remote.Options{})
		var exported bytes.Buffer
		if err := c.ExportData(t.Context(), &exported, api.ExportOptions{}); err != nil || !bytes.Equal(exported.Bytes(), data) {
			t.Errorf("exported %d of %d bytes, %v", exported.Len(), len(data), err)
		}
		if err := c.ImportData(t.Context(), bytes.NewReader(data)); err != nil || !bytes.Equal(imported, data) {
			t.Errorf("imported %d of %d bytes, %v", len(imported), len(data), err)
		}
		if err := c.ExportData(t.Context(), &failingWriter{1 << 20}, api.ExportOptions{}); !errors.Is(err, errDiskFull) {
			t.Errorf("export to a full disk: %v", err)
		}
		if err := c.ImportData(t.Context(), io.MultiReader(strings.NewReader("x"), failingReader{})); !errors.Is(err, errDiskFull) {
			t.Errorf("import from a broken file: %v", err)
		}
	})
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errDiskFull }

func TestARestartLeavesNoLocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		core := &mock.Client{}
		editor(core)
		var stopped atomic.Int32
		block(core, &stopped)
		s := serve(t, core)
		tui, gui := s.connect("tui", remote.Options{}), s.connect("gui", remote.Options{})
		if _, err := tui.LeaseRecord(t.Context(), account); err != nil {
			t.Fatal(err)
		}
		result := make(chan error, 1)
		go func() { result <- deploy(t.Context(), tui, nil) }()
		synctest.Wait()

		_ = s.http.Close() // killed: nobody says goodbye
		_ = s.net.Close()
		if err := <-result; err == nil || errors.Is(err, context.Canceled) {
			t.Errorf("the cut off operation ended with %v", err)
		}
		if err := edit(t, gui); err == nil || !strings.Contains(err.Error(), "connection refused") {
			t.Errorf("a call without a server: %v", err)
		}

		s.start(core)
		if err := edit(t, gui); err != nil {
			t.Errorf("the old session was not replaced: %v", err)
		}
	})
}

func TestThroughAProxyUnderAPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		core := &mock.Client{Overwrites: mock.ClientOverwrites{
			ListConnectorKeys: func(context.Context) ([]string, error) { return []string{"ssh"}, nil },
		}}
		var stopped atomic.Int32
		block(core, &stopped)
		behind := serve(t, core)
		target, _ := url.Parse("http://keymaster")
		proxy := httputil.NewSingleHostReverseProxy(target)
		transport := &http.Transport{DialContext: behind.net.dial}
		proxy.Transport = transport
		front := newNetwork()
		frontServer := &http.Server{Handler: http.StripPrefix("/keys", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// or it may hang up on a server that answers at once
			_ = http.NewResponseController(w).EnableFullDuplex()
			proxy.ServeHTTP(w, r)
		}))}
		go func() { _ = frontServer.Serve(front) }()
		t.Cleanup(func() { _ = frontServer.Close(); transport.CloseIdleConnections() })
		mine := &http.Transport{DialContext: front.dial}
		t.Cleanup(mine.CloseIdleConnections)
		c, err := remote.Dial(t.Context(), "http://proxy/keys/", remote.Options{HTTP: &http.Client{Transport: mine}})
		if err != nil {
			t.Fatal(err)
		}
		if ks, err := c.ListConnectorKeys(t.Context()); err != nil || len(ks) != 1 {
			t.Errorf("%v, %v", ks, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		err = deploy(ctx, c, func(p api.ProgressAccount) {
			if p.Progress == 0.5 { // came through at once
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) || stopped.Load() != 1 {
			t.Errorf("cancelled through the proxy: %v, stopped %d", err, stopped.Load())
		}
		if err := c.Close(t.Context()); err != nil {
			t.Error(err)
		}
	})
}

func TestStrangersGetNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := serve(t, &mock.Client{})
		transport := &http.Transport{DialContext: s.net.dial}
		defer transport.CloseIdleConnections()
		for _, session := range []string{"", "guess"} {
			r, _ := http.NewRequest(http.MethodPost, "http://keymaster"+keymasterv1connect.KeymasterServiceListAccountsProcedure, strings.NewReader("{}"))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Keymaster-Session", session)
			res, err := transport.RoundTrip(r)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != http.StatusUnauthorized {
				t.Errorf("session %q got %s", session, res.Status)
			}
		}
	})
}

// Every method of the service needs a call of the same name, and a decision
// whether it is critical.
func TestTheAPIIsComplete(t *testing.T) {
	calls := reflect.TypeFor[keymasterv1connect.KeymasterServiceHandler]()
	for m := range reflect.TypeFor[api.Service]().Methods() {
		if _, ok := calls.MethodByName(m.Name); !ok && m.Name != "Close" {
			t.Errorf("%s has no call", m.Name)
		}
	}
	decided := server.Decided()
	for m := range calls.Methods() {
		if !slices.Contains(decided, m.Name) {
			t.Errorf("nobody decided whether %s is critical", m.Name)
		}
	}
	for _, name := range decided {
		if _, ok := calls.MethodByName(name); !ok {
			t.Errorf("%s is no call", name)
		}
	}
	if !server.Critical("SomethingNew") || server.Critical("ListAccounts") || !server.Critical("ExportData") {
		t.Error("the wrong calls are critical")
	}
}
