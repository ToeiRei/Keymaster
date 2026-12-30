// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ipc_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/util/ipc"
)

func dial(t *testing.T, name string) error {
	t.Helper()
	conn, err := ipc.Dial(t.Context(), name)
	if err == nil {
		_ = conn.Close()
	}
	return err
}

func name(t *testing.T) string {
	return "test" + strings.ToLower(time.Now().Format("150405.000000000"))
}

func TestOneListenerAtATime(t *testing.T) {
	name := name(t)
	if err := dial(t, name); !errors.Is(err, ipc.ErrNotRunning) {
		t.Fatalf("before: %v", err)
	}
	for range 2 {
		l, err := ipc.Listen(name)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			for {
				conn, err := l.Accept()
				if err != nil {
					return
				}
				_ = conn.Close()
			}
		}()
		if _, err := ipc.Listen(name); !errors.Is(err, ipc.ErrInUse) {
			t.Errorf("a second listener: %v", err)
		}
		if err := dial(t, name); err != nil {
			t.Errorf("running: %v", err)
		}
		if err := l.Close(); err != nil {
			t.Error(err)
		}
		if err := dial(t, name); !errors.Is(err, ipc.ErrNotRunning) {
			t.Errorf("closed: %v", err)
		}
	}
}

// HTTP needs deadlines that interrupt a read, and to notice who hangs up.
func TestCarriesHTTP(t *testing.T) {
	name := name(t)
	l, err := ipc.Listen(name)
	if err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	s := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "hello")
		if r.URL.Path == "/wait" {
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
			close(gone)
		}
	})}
	served := make(chan error, 1)
	go func() { served <- s.Serve(l) }()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return ipc.Dial(ctx, name) }}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	for range 3 {
		r, err := client.Get("http://ipc/")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if string(body) != "hello" || err != nil {
			t.Fatalf("%q, %v", body, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://ipc/wait", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	_ = response.Body.Close()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Error("the server did not notice that the client left")
	}
	ctx, cancel = context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Error(err)
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		t.Error(err)
	}
}
