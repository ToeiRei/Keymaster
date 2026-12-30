// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package server

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
)

// session is one frontend and what it left on the server: running operations,
// hosts waiting to be onboarded and, in the service, its leases.
type session struct {
	server  *Server
	id      string
	number  int64
	since   time.Time
	referer string
	// caller is who opened it, for the admin UI.
	caller api.Actor
	// device is the paired device that logged in, nil for a local frontend.
	device *api.Device
	// ctx is done when the session ends.
	ctx    context.Context
	cancel context.CancelFunc
	// timer ends the session unless a call resets it in time.
	timer *time.Timer
	// calls are those still running.
	calls sync.WaitGroup

	mu         sync.Mutex
	ended      bool
	next       uint64
	operations map[uint64]*operation
	// onboardings are the hosts inspected, with the keys found there.
	onboardings map[api.OnboardingId][]api.PublicKey
	// unlocked is until when critical calls need no password.
	unlocked time.Time
}

type sessionKey struct{}

func sessionOf(ctx context.Context) *session { return ctx.Value(sessionKey{}).(*session) }

func (s *Server) open(ctx context.Context, referer string, device *api.Device) (*session, error) {
	select {
	case <-s.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if s.failed != nil {
		return nil, s.failed
	}
	life, cancel := context.WithCancel(context.Background())
	sess := &session{server: s, id: rand.Text() + rand.Text(), referer: referer, device: device, ctx: life, cancel: cancel,
		operations: map[uint64]*operation{}, onboardings: map[api.OnboardingId][]api.PublicKey{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		cancel()
		return nil, rpc.ErrSessionUnknown
	}
	s.numbers++
	sess.number, sess.since = s.numbers, time.Now()
	sess.caller, _ = ctx.Value(actorKey{}).(api.Actor)
	if device != nil {
		sess.caller = api.Actor{User: device.Name, Host: callerOf(ctx).address, Device: device.Id}
	}
	s.sessions[sess.id] = sess
	sess.timer = time.AfterFunc(api.LeaseTTL, sess.end)
	s.changed()
	return sess, nil
}

// enter admits a call and returns its context; call leave after it.
func (s *session) enter(ctx context.Context, trusted bool) (_ context.Context, leave func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return nil, nil, rpc.ErrSessionUnknown
	}
	s.timer.Reset(api.LeaseTTL)
	s.calls.Add(1)

	actor, _ := ctx.Value(actorKey{}).(api.Actor)
	if s.device != nil {
		actor = api.Actor{User: s.device.Name, Host: callerOf(ctx).address, Device: s.device.Id, Trusted: trusted}
	}
	actor.Referer = s.referer
	ctx, cancel := context.WithCancel(s.owned(api.WithActor(ctx, actor)))
	stop := context.AfterFunc(s.ctx, cancel)
	return ctx, func() {
		stop()
		cancel()
		s.calls.Done()
	}, nil
}

// owned is ctx for calls of the session.
func (s *session) owned(ctx context.Context) context.Context {
	return api.WithSession(context.WithValue(ctx, sessionKey{}, s), s.id)
}

// end cancels what the session runs, waits for it and cleans up.
func (s *session) end() {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	s.server.ending.Add(1)
	defer s.server.ending.Done()
	s.mu.Unlock()

	s.timer.Stop()
	s.cancel()
	s.calls.Wait()
	for id := range s.onboardings {
		s.server.service.CancelOnboarding(s.owned(context.Background()), id)
	}
	if e, ok := s.server.service.(api.SessionEnder); ok {
		e.EndSession(s.id)
	}
	// only now: a server without sessions has nothing left to do
	s.server.mu.Lock()
	defer s.server.mu.Unlock()
	delete(s.server.sessions, s.id)
	s.server.changed()
}

func (s *session) keepOnboarding(in api.HostInspection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onboardings[in.Id] = in.Keys
}

// found are the keys on the host inspected as id.
func (s *session) found(id api.OnboardingId) []api.PublicKey {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.onboardings[id]
}

// hasOnboarding tells whether the session inspected the host of id: ids of
// others are not its business.
func (s *session) hasOnboarding(id api.OnboardingId) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.onboardings[id]
	return ok
}

func (s *session) dropOnboarding(id api.OnboardingId) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.onboardings, id)
}

func (s *session) operation(id uint64) *operation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.operations[id]
}
