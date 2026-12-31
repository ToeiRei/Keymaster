// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package api

import "context"

// Actor is on whose behalf a call is made, for the audit log. A server sets
// it from what it knows of the caller, never from what the caller claims.
type Actor struct {
	User, Host string
	// Referer names the frontend; empty is the one the core was opened with.
	Referer string
	// Device is the paired device that calls, 0 for a frontend of this machine.
	Device DeviceId
	// Trusted tells that its network took the place of the password.
	Trusted bool
}

// String is the actor as others see them: "anna@laptop (keymaster tui)".
func (a Actor) String() string {
	s := a.User
	if a.Host != "" {
		s += "@" + a.Host
	}
	if a.Referer != "" {
		s += " (" + a.Referer + ")"
	}
	return s
}

type actorKey struct{}

// WithActor returns ctx for calls made on behalf of a.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorOf returns the actor of ctx; without one the call is made by this
// process's own user.
func ActorOf(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}
