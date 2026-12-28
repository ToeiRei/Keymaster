// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	"github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
	"github.com/toeirei/keymaster/v2/client/remote"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/core/guard"
	"github.com/toeirei/keymaster/v2/server"
)

func TestMain(m *testing.M) {
	for code, err := range map[string]error{
		"stub_down": stub.ErrDown, "stub_scripted": stub.ErrScripted, "stub_unauthorized": stub.ErrUnauthorized, "stub_aborted": stub.ErrAborted,
		"stub_cross_wired": stub.ErrCrossWired, "stub_unknown_world": stub.ErrUnknownWorld,
	} {
		rpc.RegisterError(code, err)
	}
	clienttest.Main(m, openCore, clienttest.Way{"http1", overHTTP(false)}, clienttest.Way{"http2", overHTTP(true)})
}

func openCore(_ context.Context, dbType, dsn, referer string) (api.Service, error) {
	return core.Open(config.Config{Database: config.ConfigDatabase{Type: dbType, Dsn: dsn}, Language: "en"}, referer)
}

// overHTTP opens a core of its own behind a server.
func overHTTP(http2 bool) clienttest.Factory {
	return func(ctx context.Context, dbType, dsn, referer string) (api.Service, error) {
		c, err := openCore(ctx, dbType, dsn, "server")
		if err != nil {
			return nil, err
		}
		s := server.New(guard.Wrap(c), server.Options{})
		listening := httptest.NewUnstartedServer(s)
		listening.Config.BaseContext = func(net.Listener) context.Context { return context.WithoutCancel(ctx) }
		if listening.EnableHTTP2 = http2; http2 {
			listening.StartTLS()
		} else {
			listening.Start()
		}
		far := &farCore{nil, func(ctx context.Context) error {
			s.Close()
			listening.Close()
			return c.Close(ctx)
		}}
		far.Service, err = remote.Dial(ctx, listening.URL, remote.Options{Referer: referer, HTTP: watched{listening.Client()}, Agent: func() connector.Agent { return noKeys{} }})
		if err != nil {
			return nil, errors.Join(err, far.stop(ctx))
		}
		return far, nil
	}
}

// watched looks for credentials in every answer but those that have to hold
// them.
type watched struct{ http *http.Client }

func (w watched) Do(r *http.Request) (*http.Response, error) {
	// compressed ones could hide it
	r.Header.Del("Accept-Encoding")
	r.Header.Del("Connect-Accept-Encoding")
	res, err := w.http.Do(r)
	if err != nil || strings.HasSuffix(r.URL.Path, "/ExportData") || strings.HasSuffix(r.URL.Path, "/CreateAccountTransfer") {
		return res, err
	}
	res.Body = &watchedBody{res.Body, r.URL.Path, nil}
	return res, nil
}

type watchedBody struct {
	io.ReadCloser
	path string
	last []byte
}

func (b *watchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	seen := append(b.last, p[:n]...)
	if bytes.Contains(seen, []byte(stub.WorldPrefix)) {
		return 0, errors.New("a credential in the answer to " + b.path)
	}
	b.last = bytes.Clone(seen[max(0, len(seen)-len(stub.WorldPrefix)):])
	return n, err
}

// farCore is a client whose server and core end with it.
type farCore struct {
	api.Service
	stop func(context.Context) error
}

func (f *farCore) Close(ctx context.Context) error {
	return errors.Join(f.Service.Close(ctx), f.stop(ctx))
}

// noKeys is an SSH agent for the stub connector, which never asks it.
type noKeys struct{}

func (noKeys) Keys() ([][]byte, error) { return nil, nil }

func (noKeys) Sign([]byte, []byte, string) ([]byte, error) { return nil, errors.New("no such key") }
