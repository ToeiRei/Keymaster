// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"context"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
)

// unlockTTL is how long a browser stays unlocked after its last sensitive call.
const unlockTTL = 15 * time.Minute

// Unlock lets the browser do what needs the password for a while.
func (h *adminHandler) Unlock(ctx context.Context, r *pb.UnlockRequest) (*pb.Empty, error) {
	if err := h.a.tryPassword(ctx, r.GetPassword(), true, func(ctx context.Context, password string) error {
		return h.a.Gate.CheckAdminPassword(ctx, password, true)
	}); err != nil {
		return nil, err
	}
	h.a.mu.Lock()
	defer h.a.mu.Unlock()
	adminSessionOf(ctx).unlocked = time.Now().Add(unlockTTL)
	return &pb.Empty{}, nil
}

// sensitive fails unless the browser gave the password lately: a stolen login
// is not to hand out secrets or replace everything.
func (a *admin) sensitive(ctx context.Context) error {
	sess := adminSessionOf(ctx)
	a.mu.Lock()
	now := time.Now()
	free := now.Before(sess.unlocked)
	if free {
		sess.unlocked = now.Add(unlockTTL)
	}
	a.mu.Unlock()
	if free {
		return nil
	}
	has, err := a.Gate.HasServerPassword(ctx)
	if err != nil {
		return err
	}
	if !has {
		return api.ErrNoPassword
	}
	return api.ErrPasswordNeeded
}

// SetServerPassword needs the old password if there is one.
func (h *adminHandler) SetServerPassword(ctx context.Context, r *pb.SetServerPasswordRequest) (*pb.Empty, error) {
	has, err := h.a.Gate.HasServerPassword(ctx)
	if err != nil {
		return nil, err
	}
	if has {
		if err := h.a.sensitive(ctx); err != nil {
			return nil, err
		}
	}
	return h.handler.SetServerPassword(ctx, r)
}
