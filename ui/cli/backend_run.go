// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !noserver

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/buildvars"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	"github.com/toeirei/keymaster/v2/server"
	"github.com/toeirei/keymaster/v2/util/ipc"
)

const (
	// backendCommand is the hidden command a frontend starts.
	backendCommand = "backend"
	statusPath     = "/backend/status"
	stopPath       = "/backend/stop"
)

// backendIdle is how long a backend waits for the next frontend after the
// last one left.
var backendIdle = 60 * time.Second

// backendStart is what a frontend tells the backend it starts.
type backendStart struct {
	Endpoint        string                `json:"endpoint"`
	Database        config.ConfigDatabase `json:"database"`
	KeepChangesDays int                   `json:"keep_changes_days"`
	Language        string                `json:"language"`
	Log             logSettings           `json:"log"`
}

type logSettings struct {
	Path          string `json:"path"`
	Level         string `json:"level"`
	RetentionDays int    `json:"retention_days"`
}

// newBackendCmd is the command that serves the frontends of this user on one
// database until they are gone.
func newBackendCmd() *cobra.Command {
	return &cobra.Command{
		Use:    backendCommand,
		Short:  "Serve the frontends of this user (started by them)",
		Hidden: true,
		Args:   cobra.NoArgs,
		// the frontend read the configuration already
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			cmd.Root().SilenceUsage = true
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			var start backendStart
			if err := json.NewDecoder(cmd.InOrStdin()).Decode(&start); err != nil {
				return fmt.Errorf("the backend is started by the other commands: %w", err)
			}
			appConfig = config.Config{Database: start.Database, Language: start.Language, Server: config.ConfigServer{KeepChangesDays: start.KeepChangesDays}}
			i18n.Init(start.Language)
			// before anything can replace the file
			build := buildID()
			if session := sessionFromContext(cmd.Context()); session != nil {
				if err := session.configure(0, start.Log.Path, start.Log.Level, start.Log.RetentionDays); err != nil {
					return fmt.Errorf("configure logging: %w", err)
				}
			}
			return runBackend(cmd.Context(), start.Endpoint, build, nil)
		},
	}
}

// backendServer is a running backend.
type backendServer struct {
	api *server.Server

	mu     sync.Mutex
	status backendStatus
	idle   *time.Timer
	// stop is closed when the backend has to end.
	stop chan struct{}
	// told is closed once a frontend heard that the database did not open.
	told     chan struct{}
	stopOnce sync.Once
	toldOnce sync.Once
}

// entrance is a further way in to a backend, for "keymaster serve".
type entrance interface {
	open(ctx context.Context, c *core.Core, api *server.Server, failed func()) (stop func(), err error)
}

// runBackend serves the database of appConfig until ctx is done, it is told
// to stop, or the database is lost; without a further entrance also until
// nobody needs it anymore.
func runBackend(ctx context.Context, at, build string, further entrance) error {
	// first of all: whoever has the endpoint is the backend
	listener, err := ipc.Listen(at)
	if err != nil {
		return err
	}
	b := &backendServer{status: backendStatus{Version: buildvars.Full, Build: build, PID: os.Getpid(), Since: time.Now(), Serving: further != nil},
		stop: make(chan struct{}), told: make(chan struct{})}
	b.api = server.Start(server.Options{Sessions: b.sessions})
	web := &http.Server{Handler: b.handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := web.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("backend stopped listening", "error_category", errcat.Of(err))
			b.end()
		}
	}()
	defer func() {
		// the endpoint is free only after the database is
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = web.Shutdown(ctx)
		_ = web.Close()
	}()

	c, service, err := openCore(appConfig)
	if err != nil {
		b.mu.Lock()
		b.status.Failed = time.Now()
		b.mu.Unlock()
		b.api.Ready(nil, err)
		if further != nil {
			b.closing()
			return err
		}
		select {
		case <-b.told:
		case <-b.stop:
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
		b.closing()
		return err
	}
	b.sessions(0)
	b.api.Ready(service, nil)
	slog.Info("backend started", "version", buildvars.Full)
	if further != nil {
		stop, err := further.open(ctx, c, b.api, b.end)
		if err != nil {
			b.closing()
			b.api.Close()
			return errors.Join(err, service.Close(context.WithoutCancel(ctx)))
		}
		defer stop()
	}
	why := "idle or told to"
	select {
	case <-b.stop:
	case <-ctx.Done():
		why = "terminated"
	case <-c.Done():
		// the next backend may get it back
		why = "database lock lost"
	}
	b.closing()
	b.api.Close()
	err = service.Close(context.WithoutCancel(ctx))
	slog.Info("backend stopped", "reason", why)
	if errors.Is(err, api.ErrLockLost) && further == nil {
		return nil
	}
	return err
}

func (b *backendServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+statusPath, func(w http.ResponseWriter, _ *http.Request) {
		b.mu.Lock()
		status := b.status
		b.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
	})
	mux.HandleFunc("POST "+stopPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("force") == "" && !b.ending() && (b.status.Serving || !b.api.CloseIdle()) {
			w.WriteHeader(http.StatusConflict)
			return
		}
		b.end()
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		b.api.ServeHTTP(w, r)
		if strings.HasSuffix(r.URL.Path, "/OpenSession") {
			b.toldOnce.Do(func() { close(b.told) })
		}
	})
	return mux
}

// end makes the backend stop.
func (b *backendServer) end() { b.stopOnce.Do(func() { close(b.stop) }) }

// ending tells whether the backend serves nobody anymore.
func (b *backendServer) ending() bool {
	select {
	case <-b.stop:
		return true
	default:
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.status.Closing || !b.status.Failed.IsZero()
	}
}

func (b *backendServer) closing() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.status.Closing = true
	if b.idle != nil {
		b.idle.Stop()
	}
}

// sessions counts the frontends and stops the backend a while after the last
// one left.
func (b *backendServer) sessions(open int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.idle != nil {
		b.idle.Stop()
	}
	b.status.Sessions = open
	if open == 0 && !b.status.Closing && !b.status.Serving {
		b.idle = time.AfterFunc(backendIdle, func() {
			if b.api.CloseIdle() {
				b.end()
			}
		})
	}
}
