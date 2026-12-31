// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !noserver

package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/util/ipc"
)

// envTestIdle and envTestBuild change the backends the tests start.
const (
	envTestIdle  = "KEYMASTER_TEST_IDLE"
	envTestBuild = "KEYMASTER_TEST_BUILD"
)

// TestMain is also the backend: the frontends under test start this program.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == backendCommand {
		if idle, err := time.ParseDuration(os.Getenv(envTestIdle)); err == nil {
			backendIdle = idle
		}
		if build := os.Getenv(envTestBuild); build != "" {
			buildID = func() string { return build }
		}
		if err := Execute(); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if err := os.Setenv(envBackend, "inprocess"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// backendFor is the way to the backend of a new database, which is stopped
// with the test.
func backendFor(t *testing.T) (config.Config, *backend) {
	t.Helper()
	t.Setenv(envBackend, "")
	noLog := ""
	cfg := config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: filepath.Join(t.TempDir(), "keymaster.db")},
		Language: "en", Logging: config.ConfigLogging{Path: &noLog, Level: "info"}}
	at, err := endpointOf(cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	b := newBackend(cfg, at)
	t.Cleanup(func() {
		if _, err := b.stop(context.Background(), true); err != nil && !errors.Is(err, ipc.ErrNotRunning) {
			t.Errorf("stop the backend: %v", err)
		}
		b.http.CloseIdleConnections()
	})
	return cfg, b
}

func connect(t *testing.T, cfg config.Config) client.Client {
	t.Helper()
	c, err := newClient(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func closed(t *testing.T, c client.Client) {
	t.Helper()
	if err := c.Close(context.Background()); err != nil {
		t.Errorf("close: %v", err)
	}
}

func status(t *testing.T, b *backend) backendStatus {
	t.Helper()
	s, err := b.status(noStart(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFrontendsShareOneBackend(t *testing.T) {
	cfg, b := backendFor(t)
	const n = 10
	clients := make([]client.Client, n)
	var wait sync.WaitGroup
	for i := range n {
		wait.Go(func() {
			c, err := newClient(t.Context(), cfg)
			if err != nil {
				t.Error(err)
				return
			}
			clients[i] = c
			if err := c.EditTag(t.Context(), fmt.Sprintf("tag%d", i), client.Tag{Name: fmt.Sprintf("tag%d", i), Color: "red"}); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if t.Failed() {
		return
	}
	if s := status(t, b); s.Sessions != n || s.PID == os.Getpid() || s.Closing {
		t.Errorf("%+v", s)
	}
	if tags, err := clients[0].ListTags(t.Context()); len(tags) != n || err != nil {
		t.Errorf("%d tags, %v", len(tags), err)
	}
	if stopped, err := b.stop(t.Context(), false); stopped || err != nil {
		t.Errorf("stopped in use: %v, %v", stopped, err)
	}
	for _, c := range clients {
		closed(t, c)
	}
	if stopped, err := b.stop(t.Context(), false); !stopped || err != nil {
		t.Errorf("not stopped: %v, %v", stopped, err)
	}
	if _, err := b.status(noStart(t.Context())); !errors.Is(err, ipc.ErrNotRunning) {
		t.Errorf("after the stop: %v", err)
	}
}

func TestABackendEndsWithoutFrontends(t *testing.T) {
	t.Setenv(envTestIdle, "300ms")
	cfg, b := backendFor(t)
	c := connect(t, cfg)
	time.Sleep(600 * time.Millisecond)
	status(t, b) // in use, it stays
	closed(t, c)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := b.status(noStart(t.Context())); errors.Is(err, ipc.ErrNotRunning) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("still running")
		}
	}
	// the database is free at once
	t.Setenv(envBackend, "inprocess")
	closed(t, connect(t, cfg))
}

func TestAFrontendOutlivesItsBackend(t *testing.T) {
	cfg, b := backendFor(t)
	c := connect(t, cfg)
	defer closed(t, c)
	if err := c.EditTag(t.Context(), "before", client.Tag{Name: "before", Color: "red"}); err != nil {
		t.Fatal(err)
	}
	first := status(t, b).PID
	if stopped, err := b.stop(t.Context(), true); !stopped || err != nil {
		t.Fatalf("%v, %v", stopped, err)
	}
	if tags, err := c.ListTags(t.Context()); len(tags) != 1 || err != nil {
		t.Fatalf("%v, %v", tags, err)
	}
	if s := status(t, b); s.PID == first || s.Sessions != 1 {
		t.Errorf("%+v after %d", s, first)
	}
}

func TestClosingNeedsNoBackend(t *testing.T) {
	cfg, b := backendFor(t)
	c := connect(t, cfg)
	if stopped, err := b.stop(t.Context(), true); !stopped || err != nil {
		t.Fatalf("%v, %v", stopped, err)
	}
	closed(t, c)
	if _, err := b.status(noStart(t.Context())); !errors.Is(err, ipc.ErrNotRunning) {
		t.Errorf("closing started one: %v", err)
	}
}

func TestStartupErrorsReachTheFrontends(t *testing.T) {
	cfg, _ := backendFor(t)
	t.Setenv(envBackend, "inprocess")
	other := connect(t, cfg)
	t.Setenv(envBackend, "")
	var wait sync.WaitGroup
	for range 3 {
		wait.Go(func() {
			if _, err := newClient(t.Context(), cfg); !errors.Is(err, client.ErrLocked) || !strings.Contains(err.Error(), "expires in") {
				t.Errorf("in use: %v", err)
			}
		})
	}
	wait.Wait()
	closed(t, other)
	closed(t, connect(t, cfg))

	cfg.Database.Dsn = filepath.Join(filepath.Dir(cfg.Database.Dsn), "missing", "keymaster.db")
	if _, err := newClient(t.Context(), cfg); err == nil {
		t.Error("a database in a missing directory opened")
	}
}

// A backend whose database was in use stays a moment to tell; by then the
// database may be free.
func TestAnOldStartupErrorIsNotRepeated(t *testing.T) {
	cfg, b := backendFor(t)
	t.Setenv(envBackend, "inprocess")
	other := connect(t, cfg)
	t.Setenv(envBackend, "")
	first, err := b.status(t.Context()) // starts it, but does not ask for the error
	if err != nil {
		t.Fatal(err)
	}
	// long enough to fail, shorter than it stays
	time.Sleep(2 * time.Second)
	if s := status(t, b); s.PID != first.PID {
		t.Fatalf("%+v replaced %+v", s, first)
	}
	closed(t, other)
	defer closed(t, connect(t, cfg))
	if s := status(t, b); s.PID == first.PID || s.Sessions != 1 {
		t.Errorf("%+v after %+v", s, first)
	}
}

// Of several backends started at once, a slow one can take the place of the
// first when that has ended already.
func TestStopEndsABackendThatStartedLate(t *testing.T) {
	_, b := backendFor(t)
	l, err := ipc.Listen(b.at.name)
	if err != nil {
		t.Fatal(err)
	}
	var told atomic.Int32
	web := &http.Server{ReadHeaderTimeout: time.Second}
	web.Handler = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		// the first is replaced without a gap
		if told.Add(1) == 2 {
			go func() { _ = web.Shutdown(context.Background()) }()
		}
	})
	go func() { _ = web.Serve(l) }()
	t.Cleanup(func() { _ = web.Close() })
	if stopped, err := b.stop(t.Context(), true); !stopped || err != nil {
		t.Errorf("not stopped: %v, %v", stopped, err)
	}
}

func TestAnotherVersionIsReplacedUnlessInUse(t *testing.T) {
	t.Setenv(envTestBuild, "older")
	cfg, b := backendFor(t)
	current := buildID
	buildID = func() string { return "older" }
	defer func() { buildID = current }()
	older := connect(t, cfg)
	pid := status(t, b).PID

	buildID = current
	t.Setenv(envTestBuild, "")
	if _, err := newClient(t.Context(), cfg); err == nil || !strings.Contains(err.Error(), "server stop --force") {
		t.Errorf("in use: %v", err)
	}
	closed(t, older)
	defer closed(t, connect(t, cfg))
	if s := status(t, b); s.PID == pid || s.Build != current() {
		t.Errorf("%+v, not replaced", s)
	}
}

func TestADatabaseHasOneEndpoint(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	at := func(kind, dsn string) string {
		t.Helper()
		e, err := endpointOf(config.ConfigDatabase{Type: kind, Dsn: dsn})
		if err != nil {
			t.Fatal(err)
		}
		if kind == "sqlite" && e.name != "" && !strings.Contains(filepath.FromSlash(e.database.Dsn), dir) {
			t.Errorf("%s became %s, which depends on the directory", dsn, e.database.Dsn)
		}
		return e.name
	}
	want := at("sqlite", "./keymaster.db")
	same := []string{"keymaster.db", filepath.Join(dir, "x", "..", "keymaster.db"), "keymaster.db?_pragma=busy_timeout(1)", "file:keymaster.db?mode=rwc"}
	if runtime.GOOS == "windows" {
		same = append(same, "KEYMASTER.db", "file:///"+filepath.ToSlash(dir)+"/keymaster.db")
	} else {
		same = append(same, "file://"+dir+"/keymaster.db")
	}
	for _, dsn := range same {
		if at("sqlite", dsn) != want {
			t.Errorf("%s has another endpoint", dsn)
		}
	}
	if err := os.WriteFile("keymaster.db", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if at("sqlite", "keymaster.db") != want {
		t.Error("creating the database moves its endpoint")
	}
	if at("sqlite", "other.db") == want || at("postgres", "keymaster.db") == want {
		t.Error("two databases share an endpoint")
	}
	for _, dsn := range []string{":memory:", "file::memory:?cache=shared", "file:x?mode=memory"} {
		if at("sqlite", dsn) != "" {
			t.Errorf("%s has an endpoint", dsn)
		}
	}
	// a hash of a password is no place to keep it
	for _, format := range []string{"postgres://km:%s@db/keys", "host=db user=km password=%s", "km:%s@tcp(db)/keys"} {
		if at("postgres", fmt.Sprintf(format, "one")) != at("postgres", fmt.Sprintf(format, "two")) {
			t.Errorf("%s: the endpoint tells the password", format)
		}
	}
}

func TestServerCommands(t *testing.T) {
	cfg, _ := backendFor(t)
	configFile := filepath.Join(t.TempDir(), "keymaster.yaml")
	if err := os.WriteFile(configFile, []byte("language: en\nlogging:\n  path: \"\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		var out strings.Builder
		root := NewRootCmd()
		root.SetArgs(append(args, "--config", configFile, "--database.type", "sqlite", "--database.dsn", cfg.Database.Dsn))
		root.SetOut(&out)
		root.SetErr(&out)
		err := root.ExecuteContext(context.Background())
		return out.String(), err
	}
	for _, args := range [][]string{{"server", "status"}, {"server", "stop"}} {
		if out, err := run(args...); out != "not running\n" || err != nil {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
	c := connect(t, cfg)
	if out, err := run("server", "status"); !strings.HasPrefix(out, "running\n") || !strings.HasSuffix(out, "in use by: 1\n") || err != nil {
		t.Errorf("%q, %v", out, err)
	}
	if _, err := run("server", "stop", "--force=false"); err == nil {
		t.Error("stopped in use")
	}
	if out, err := run("server", "stop", "--force"); out != "stopped\n" || err != nil {
		t.Errorf("%q, %v", out, err)
	}
	closed(t, c)
}
