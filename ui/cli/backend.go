// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !noserver

package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/remote"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/util/ipc"
)

// envBackend set to "inprocess" makes every frontend open the database
// itself, for tests and troubleshooting.
const envBackend = "KEYMASTER_BACKEND"

const (
	// backendURL reaches the backend; its connections go to the endpoint.
	backendURL = "http://backend"
	// startTimeout is how long a started backend may take to listen; opening
	// the database comes after that.
	startTimeout = 15 * time.Second
	// closeTimeout is how long a closing backend may take: open transactions
	// have 10 seconds.
	closeTimeout = 20 * time.Second
)

// endpoint is where the backend of a database listens.
type endpoint struct {
	// name is "" for a database that only one process can use.
	name string
	// database works from every directory.
	database config.ConfigDatabase
}

// endpointOf finds the endpoint of db: the same for every way to write the
// path of a SQLite file.
func endpointOf(db config.ConfigDatabase) (endpoint, error) {
	id := db.Dsn
	switch db.Type {
	case "sqlite":
		if strings.Contains(db.Dsn, ":memory:") || strings.Contains(db.Dsn, "mode=memory") {
			return endpoint{"", db}, nil
		}
		path, query, hasQuery := strings.Cut(db.Dsn, "?")
		path, isURI := strings.CutPrefix(path, "file:")
		if isURI {
			var err error
			if path, err = url.PathUnescape(path); err != nil {
				return endpoint{}, fmt.Errorf("database path: %w", err)
			}
			if after, ok := strings.CutPrefix(path, "//"); ok {
				path = strings.TrimPrefix(after, "localhost")
			}
			if runtime.GOOS == "windows" && len(path) > 2 && path[0] == '/' && path[2] == ':' {
				path = path[1:]
			}
		}
		path, err := filepath.Abs(path)
		if err != nil {
			return endpoint{}, fmt.Errorf("database path: %w", err)
		}
		id = path
		if real, err := filepath.EvalSymlinks(path); err == nil {
			id = real
		} else if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
			id = filepath.Join(dir, filepath.Base(path))
		}
		if runtime.GOOS == "windows" {
			id = strings.ToLower(id)
		}
		db.Dsn = path
		if isURI {
			db.Dsn = "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(path))
		}
		if hasQuery {
			db.Dsn += "?" + query
		}
	case "postgres", "mysql":
		// others can see the name, and could guess a password from its hash
		if u, err := url.Parse(id); err == nil && u.User != nil {
			u.User = url.User(u.User.Username())
			id = u.String()
		}
		for _, secret := range dsnSecrets(db.Dsn) {
			if secret != db.Dsn {
				id = strings.ReplaceAll(id, secret, "")
			}
		}
	default:
		return endpoint{"", db}, nil
	}
	sum := sha256.Sum256([]byte(db.Type + "\x00" + id))
	return endpoint{hex.EncodeToString(sum[:16]), db}, nil
}

// buildID names this program: only the same one understands a backend for
// sure. Builds without a version of their own differ by their file.
var buildID = sync.OnceValue(func() string {
	id := buildvars.Full + " " + buildvars.Commit
	if buildvars.Full != "dev" && !strings.HasSuffix(buildvars.Full, "+dirty") && !strings.HasSuffix(buildvars.Commit, "*") {
		return id
	}
	if exe, err := os.Executable(); err == nil {
		if info, err := os.Stat(exe); err == nil {
			id += fmt.Sprintf(" %d %d", info.Size(), info.ModTime().UnixNano())
		}
	}
	return id
})

// backendStatus is what a backend tells about itself.
type backendStatus struct {
	Version string    `json:"version"`
	Build   string    `json:"build"`
	PID     int       `json:"pid"`
	Since   time.Time `json:"since"`
	// Sessions are the open frontends.
	Sessions int `json:"sessions"`
	// Serving backends are run by "keymaster serve", which does not end them.
	Serving bool `json:"serving"`
	// Closing backends take no more sessions.
	Closing bool `json:"closing"`
	// Failed is when the database did not open, if so.
	Failed time.Time `json:"failed"`
}

// backend is the way to the backend of a database.
type backend struct {
	at    endpoint
	start backendStart
	http  *http.Client
	// closing is set once this frontend needs no backend anymore.
	closing atomic.Bool
	// starting lets one connection at a time start a backend.
	starting sync.Mutex
}

func newBackend(cfg config.Config, at endpoint) *backend {
	log := profileLogPath(logPath(cfg.Logging), activeProfile)
	if abs, err := filepath.Abs(log); err == nil && log != "" {
		log = abs
	}
	b := &backend{at: at, start: backendStart{at.name, at.database, cfg.Server.KeepChangesDays, cfg.Language, logSettings{log, cfg.Logging.Level, cfg.Logging.RetentionDays}}}
	b.http = &http.Client{Transport: &http.Transport{DialContext: b.dial, MaxIdleConnsPerHost: 8, IdleConnTimeout: 30 * time.Second}}
	return b
}

type noStartKey struct{}

// noStart is ctx for calls that make no sense to a backend just started.
func noStart(ctx context.Context) context.Context { return context.WithValue(ctx, noStartKey{}, true) }

// RoundTrip keeps the calls that only keep a session alive from starting a
// backend that was stopped.
func (b *backend) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Path, "/KeepAlive") {
		r = r.WithContext(noStart(r.Context()))
	}
	return b.http.Transport.RoundTrip(r)
}

// *[backend] implements [http.RoundTripper]
var _ http.RoundTripper = (*backend)(nil)

// dial connects to the backend and starts it if there is none: also when
// this frontend slept for so long that its backend is gone.
func (b *backend) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	conn, err := ipc.Dial(ctx, b.at.name)
	if !errors.Is(err, ipc.ErrNotRunning) || ctx.Value(noStartKey{}) != nil || b.closing.Load() {
		return conn, err
	}
	b.starting.Lock()
	defer b.starting.Unlock()
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	// one that ends at once met another that was faster; the next try finds it
	var ended <-chan error
	for tries := 0; ; {
		if conn, err := ipc.Dial(ctx, b.at.name); !errors.Is(err, ipc.ErrNotRunning) {
			return conn, err
		}
		if ended == nil {
			if tries++; tries > 5 {
				return nil, startError{err}
			}
			if ended, err = b.launch(); err != nil {
				return nil, startError{err}
			}
		}
		select {
		case <-ctx.Done():
			return nil, startError{ctx.Err()}
		case err = <-ended:
			if ended = nil; err == nil {
				err = errors.New("it ended at once")
			}
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// startError is why there is no backend.
type startError struct{ err error }

func (e startError) Error() string {
	return fmt.Sprintf("the background process did not start: %v (%s=inprocess works without it)", e.err, envBackend)
}

func (e startError) Unwrap() error { return e.err }

// launch starts this program as the backend, apart from this process and its
// terminal. The channel tells when it ended.
func (b *backend) launch() (<-chan error, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	start, err := json.Marshal(b.start)
	if err != nil {
		return nil, err
	}
	run := func(detach func(*exec.Cmd)) (<-chan error, error) {
		cmd := exec.Command(exe, backendCommand)
		detach(cmd)
		if b.at.database.Type == "sqlite" {
			// its path is absolute; do not keep the user's directory in use
			cmd.Dir = os.TempDir()
		}
		// other users can read arguments, but not this
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, errors.Join(err, in.Close())
		}
		// if this fails, the process ends, and how it does says more
		_, _ = in.Write(start)
		_ = in.Close()
		ended := make(chan error, 1)
		go func() { ended <- cmd.Wait() }()
		return ended, nil
	}
	var ended <-chan error
	for _, detach := range detached {
		if ended, err = run(detach); err == nil {
			return ended, nil
		}
	}
	return nil, err
}

// status asks the backend about itself.
func (b *backend) status(ctx context.Context) (backendStatus, error) {
	var s backendStatus
	_, err := b.ask(ctx, http.MethodGet, statusPath, &s)
	return s, err
}

// stop ends the backend and waits until it is gone; without force only one
// that nobody uses. It tells whether there is none now.
func (b *backend) stop(ctx context.Context, force bool) (bool, error) {
	ctx, cancel := context.WithTimeout(noStart(ctx), closeTimeout)
	defer cancel()
	path := stopPath
	if force {
		path += "?force=1"
	}
	for asked := false; ; asked = true {
		// again each time: one that started late may have taken its place
		code, err := b.ask(ctx, http.MethodPost, path, nil)
		switch {
		case asked && errors.Is(err, ipc.ErrNotRunning):
			return true, nil
		case !asked && err != nil:
			return false, err
		case err == nil && code == http.StatusConflict:
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, fmt.Errorf("the backend is still closing: %w", ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (b *backend) ask(ctx context.Context, method, path string, answer any) (int, error) {
	r, err := http.NewRequestWithContext(ctx, method, backendURL+path, nil)
	if err != nil {
		return 0, err
	}
	response, err := b.http.Do(r)
	if err != nil {
		if u, ok := errors.AsType[*url.Error](err); ok {
			err = u.Err
		}
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	if answer != nil {
		err = json.NewDecoder(response.Body).Decode(answer)
	} else {
		_, err = io.Copy(io.Discard, response.Body)
	}
	return response.StatusCode, err
}

// backendClient is a client whose backend may be gone when it closes.
type backendClient struct {
	*remote.Client
	b *backend
}

func (c backendClient) Close(ctx context.Context) error {
	c.b.closing.Store(true)
	defer c.b.http.CloseIdleConnections()
	if err := c.Client.Close(ctx); err != nil && !errors.Is(err, remote.ErrUnreachable) {
		return err
	}
	return nil
}

// connectBackend starts a session with the backend at the endpoint; one of
// another version is replaced if nobody uses it.
func connectBackend(ctx context.Context, cfg config.Config, at endpoint) (client.Client, error) {
	b := newBackend(cfg, at)
	since := time.Now()
	deadline := since.Add(closeTimeout)
	for {
		c, err := b.connect(ctx, since)
		if err == nil {
			return c, nil
		}
		b.http.CloseIdleConnections()
		if !gone(err) || time.Now().After(deadline) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

var errBackendClosing = errors.New("the backend is closing")

// gone tells whether err comes from a backend that ended meanwhile; then the
// next one may be there.
func gone(err error) bool {
	return errors.Is(err, errBackendClosing) || errors.Is(err, ipc.ErrNotRunning) || ipc.HungUp(err)
}

// connect starts a session for a frontend that wants one since then.
func (b *backend) connect(ctx context.Context, since time.Time) (client.Client, error) {
	s, err := b.status(ctx)
	if err != nil {
		return nil, err
	}
	if s.Closing {
		return nil, errBackendClosing
	}
	if s.Build != buildID() {
		stopped, err := b.stop(ctx, false)
		if err != nil {
			return nil, err
		}
		if !stopped {
			return nil, fmt.Errorf("another version of Keymaster (%s) is still running on this database; close it, or end it with 'keymaster server stop --force'", s.Version)
		}
		return nil, errBackendClosing
	}
	if !s.Failed.IsZero() && s.Failed.Before(since) {
		// what it has to tell may be over
		if _, err := b.ask(noStart(ctx), http.MethodPost, stopPath, nil); err != nil {
			return nil, err
		}
		return nil, errBackendClosing
	}
	c, err := remote.Dial(ctx, backendURL, remote.Options{Referer: cliAuditReferrer(), HTTP: &http.Client{Transport: b}})
	if _, ok := errors.AsType[startError](err); errors.Is(err, remote.ErrUnreachable) && !ok {
		return nil, errors.Join(errBackendClosing, err)
	}
	if err != nil {
		return nil, err
	}
	return backendClient{c, b}, nil
}
