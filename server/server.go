// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package server is the API: it offers an [api.Service] to clients over HTTP,
// the other end of package client/remote. It does not listen itself. The
// [Server] as a handler does not check who calls, so whatever serves it has
// to; [Server.Remote] is the handler for everyone else.
package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/user"
	"slices"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	"github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1/keymasterv1connect"
	"github.com/toeirei/keymaster/v2/internal/errcat"
)

const (
	// maxRequest bounds a request; imports come in parts.
	maxRequest = 4 << 20
	// heartbeat keeps proxies from closing the stream of a quiet operation.
	heartbeat = 20 * time.Second
	// answerTimeout is how long a question waits before it counts as aborted,
	// so an absent user does not keep others out.
	answerTimeout = 5 * time.Minute
	// writeTimeout is how long a client may take to read an event.
	writeTimeout = 30 * time.Second
)

// Options are what the program that serves the API knows about its callers.
type Options struct {
	// Actor names the caller of a request for the audit log and for others
	// who wait for it. Nil names the user of this process, which fits a server
	// only that user can reach.
	Actor func(r *http.Request) api.Actor
	// Sessions hears how many sessions are open whenever that changes. It must
	// not call the server.
	Sessions func(open int)
}

// Server is an [http.Handler] for the API.
type Server struct {
	options Options
	handler http.Handler
	// ready is closed once service or failed is set.
	ready   chan struct{}
	service api.Service
	failed  error

	mu       sync.Mutex
	closed   bool
	sessions map[string]*session
	// numbers name sessions without giving their secret away.
	numbers int64
	// unlocked is until when devices need no password for critical calls; locks
	// counts how often that ended for some, so a check that began before is void.
	unlocked map[api.DeviceId]time.Time
	locks    int
	// admin is the admin UI, nil without one.
	admin *admin
	// ending counts sessions being ended, see [Server.Close].
	ending sync.WaitGroup
}

// *[Server] implements [http.Handler]
var _ http.Handler = (*Server)(nil)

// New offers service; package core/guard keeps its callers apart.
func New(service api.Service, options Options) *Server {
	s := Start(options)
	s.Ready(service, nil)
	return s
}

// Start is [New] for a service that is still being opened: frontends wait
// for [Server.Ready] to start their session.
func Start(options Options) *Server {
	if options.Actor == nil {
		self := api.Actor{User: "?"}
		if u, err := user.Current(); err == nil {
			self.User = u.Username
		}
		self.Host, _ = os.Hostname()
		options.Actor = func(*http.Request) api.Actor { return self }
	}
	s := &Server{options: options, ready: make(chan struct{}), sessions: map[string]*session{}, unlocked: map[api.DeviceId]time.Time{}}
	mux := http.NewServeMux()
	mux.Handle(keymasterv1connect.NewKeymasterServiceHandler(&handler{s},
		connect.WithInterceptors(sessions{s}), connect.WithReadMaxBytes(maxRequest)))
	s.handler = mux
	return s
}

// Ready offers service from now on, or tells all who wait and come why there
// is none. Call it once.
func (s *Server) Ready(service api.Service, err error) {
	s.service, s.failed = service, err
	close(s.ready)
}

type actorKey struct{}
type responseKey struct{}

// ServeHTTP implements [http.Handler].
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := context.WithValue(r.Context(), actorKey{}, s.options.Actor(r))
	ctx = context.WithValue(ctx, responseKey{}, http.NewResponseController(w))
	s.handler.ServeHTTP(w, r.WithContext(ctx))
}

// CloseIdle closes the server if it has no session, and tells whether it did.
func (s *Server) CloseIdle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed && len(s.sessions) == 0 {
		s.closed = true
		return true
	}
	return false
}

// changed reports the number of sessions; the caller holds mu.
func (s *Server) changed() {
	if s.options.Sessions != nil {
		s.options.Sessions(len(s.sessions))
	}
}

// Close ends all sessions with their operations and waits for them. The
// service stays open.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	open := make([]*session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		open = append(open, sess)
	}
	if s.admin != nil {
		s.admin.dropOthers(context.Background())
	}
	s.mu.Unlock()
	if s.admin != nil {
		s.admin.endJob()
	}
	for _, sess := range open {
		sess.end()
	}
	s.ending.Wait()
}

// sessions is the interceptor that finds the session of each call and
// prepares its errors for the wire.
type sessions struct{ s *Server }

// sessions implements [connect.Interceptor]
var _ connect.Interceptor = sessions{}

func (i sessions) enter(ctx context.Context, spec connect.Spec, header http.Header) (context.Context, func(), error) {
	caller := callerOf(ctx)
	switch spec.Procedure {
	case keymasterv1connect.KeymasterServiceOpenSessionProcedure:
		if caller != nil {
			return nil, nil, api.ErrLoginNeeded
		}
		return ctx, func() {}, nil
	case keymasterv1connect.KeymasterServiceStartLoginProcedure, keymasterv1connect.KeymasterServiceLoginProcedure:
		return ctx, func() {}, nil
	}
	i.s.mu.Lock()
	sess := i.s.sessions[header.Get(rpc.SessionHeader)]
	i.s.mu.Unlock()
	// one session cannot come both ways
	if sess == nil || (sess.device != nil) != (caller != nil) {
		return nil, nil, rpc.ErrSessionUnknown
	}
	if spec.Procedure == keymasterv1connect.KeymasterServiceCloseSessionProcedure {
		// it waits for the session's calls, so it is none of them
		return sess.owned(ctx), func() {}, nil
	}
	trusted := false
	if caller != nil {
		var err error
		if trusted, err = caller.admit(ctx, sess, spec.Procedure); err != nil {
			return nil, nil, err
		}
	}
	return sess.enter(ctx, trusted)
}

func (i sessions) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, r connect.AnyRequest) (connect.AnyResponse, error) {
		ctx, leave, err := i.enter(ctx, r.Spec(), r.Header())
		if err != nil {
			return nil, failure(err)
		}
		defer leave()
		if response, _ := ctx.Value(responseKey{}).(*http.ResponseController); response != nil {
			// the request is through, see readTimeout
			_ = response.SetReadDeadline(time.Time{})
		}
		res, err := next(ctx, r)
		return res, failure(err)
	}
}

func (i sessions) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		ctx, leave, err := i.enter(ctx, conn.Spec(), conn.RequestHeader())
		if err != nil {
			return failure(err)
		}
		defer leave()
		return failure(next(ctx, conn))
	}
}

func (sessions) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// failure is err for the wire: package rpc makes it again from the detail,
// the code is for everyone else.
func failure(err error) error {
	if err == nil {
		return nil
	}
	is := func(known ...error) bool {
		return slices.ContainsFunc(known, func(k error) bool { return errors.Is(err, k) })
	}
	code := connect.CodeUnknown
	if is(api.ErrPasswordNeeded, api.ErrNoPassword, api.ErrDeviceLocked, api.ErrPasswordWrong, api.ErrAdminPIN, api.ErrAdminPaused) {
		code = connect.CodePermissionDenied
	}
	if is(rpc.ErrSessionUnknown, api.ErrLoginNeeded, api.ErrLoginInvalid, api.ErrDeviceUnknown, api.ErrAdminLogin, api.ErrAdminLink) {
		code = connect.CodeUnauthenticated
	} else if c, ok := map[string]connect.Code{
		"canceled": connect.CodeCanceled, "timeout": connect.CodeDeadlineExceeded, "not_found": connect.CodeNotFound,
		"permission_denied": connect.CodePermissionDenied, "already_exists": connect.CodeAlreadyExists,
	}[errcat.Of(err)]; ok {
		code = c
	}
	if is(api.ErrRollbackChanged) {
		code = connect.CodeAborted
	}
	failed := connect.NewError(code, err)
	if detail, err := connect.NewErrorDetail(rpc.FromError(err)); err == nil {
		failed.AddDetail(detail)
	}
	return failed
}
