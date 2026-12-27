// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/internal/errcat"
)

// job is work for the admin UI that goes on without a browser.
type job struct {
	id      int64
	kind    pb.JobKind
	actor   api.Actor
	started time.Time
	cancel  context.CancelFunc
	// done is closed when it has ended.
	done chan struct{}

	// guarded by admin.mu
	ended    time.Time
	err      error
	total    int
	names    map[api.AccountId]string
	accounts map[api.AccountId]*api.ProgressAccountWithError
	saved    string
}

// jobNames are what jobs are called for others who have to wait.
var jobNames = map[pb.JobKind]string{
	pb.JobKind_JOB_KIND_MAINTAIN:    "operation.maintain",
	pb.JobKind_JOB_KIND_ROTATE_KEYS: "operation.rotate",
	pb.JobKind_JOB_KIND_RESTORE:     "operation.import",
	pb.JobKind_JOB_KIND_MOVE:        "operation.move",
}

// startJob runs work as the calling browser, which may leave.
func (a *admin) startJob(ctx context.Context, kind pb.JobKind, work func(ctx context.Context, j *job) error) (*pb.Job, error) {
	actor, _ := api.ActorOf(ctx)
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	if a.s.closed {
		return nil, rpc.ErrSessionUnknown
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if j := a.job; j != nil && j.ended.IsZero() {
		return nil, i18n.WrapError(api.ErrBusy, "errors.client.database_busy", i18n.Text(jobNames[j.kind]), j.actor.String())
	}
	a.s.numbers++
	run, cancel := context.WithCancel(api.WithSession(api.WithActor(context.Background(), actor), adminSessionOf(ctx).id))
	j := &job{id: a.s.numbers, kind: kind, actor: actor, started: time.Now(), cancel: cancel, done: make(chan struct{})}
	a.job = j
	go func() {
		defer close(j.done)
		defer cancel()
		err := work(run, j)
		a.mu.Lock()
		j.ended, j.err = time.Now(), err
		a.mu.Unlock()
		if err != nil {
			slog.WarnContext(run, "job of the admin UI failed", "job", kind.String(), "error_category", errcat.Of(err))
		}
	}()
	return a.jobForWire(j), nil
}

// endJob cancels what runs and waits for it.
func (a *admin) endJob() {
	a.mu.Lock()
	j := a.job
	a.mu.Unlock()
	if j != nil {
		j.cancel()
		<-j.done
	}
}

// jobForWire is j as it is now; the caller holds mu.
func (a *admin) jobForWire(j *job) *pb.Job {
	p := &pb.Job{Id: j.id, Kind: j.kind, User: j.actor.User, Started: rpc.FromTime(j.started), Ended: rpc.FromTime(j.ended), Total: int64(j.total), Saved: j.saved}
	if j.err != nil {
		p.Error = rpc.FromError(j.err)
	}
	for id, account := range j.accounts {
		if account.Progress >= 1 {
			p.Done++
		}
		if account.Err != nil {
			p.Failures = append(p.Failures, &pb.JobFailure{Account: j.names[id], Error: rpc.FromError(account.Err)})
		}
	}
	slices.SortFunc(p.Failures, func(a, b *pb.JobFailure) int { return strings.Compare(a.GetAccount(), b.GetAccount()) })
	return p
}

func (h *adminHandler) StartJob(ctx context.Context, r *pb.StartJobRequest) (*pb.Job, error) {
	switch r.GetKind() {
	case pb.JobKind_JOB_KIND_MAINTAIN:
		return h.a.startJob(ctx, r.GetKind(), func(ctx context.Context, _ *job) error { return h.s.service.MaintainDatabase(ctx) })
	case pb.JobKind_JOB_KIND_ROTATE_KEYS:
		if err := h.a.sensitive(ctx); err != nil {
			return nil, err
		}
		return h.a.startJob(ctx, r.GetKind(), func(ctx context.Context, j *job) error { return h.a.rotateAll(ctx, j, r.GetKeyType()) })
	}
	return nil, errors.New("unknown job")
}

func (h *adminHandler) GetJob(context.Context, *pb.GetJobRequest) (*pb.GetJobResponse, error) {
	h.a.mu.Lock()
	defer h.a.mu.Unlock()
	if h.a.job == nil {
		return &pb.GetJobResponse{}, nil
	}
	return &pb.GetJobResponse{Job: h.a.jobForWire(h.a.job)}, nil
}

func (h *adminHandler) CancelJob(_ context.Context, r *pb.CancelJobRequest) (*pb.Empty, error) {
	h.a.mu.Lock()
	defer h.a.mu.Unlock()
	if j := h.a.job; j != nil && j.id == r.GetId() {
		j.cancel()
	}
	return &pb.Empty{}, nil
}

// rotateAll replaces the keys of all active accounts.
func (a *admin) rotateAll(ctx context.Context, j *job, keyType string) error {
	accounts, err := a.s.service.ListAccounts(ctx)
	if err != nil {
		return err
	}
	accounts = slices.DeleteFunc(accounts, func(account api.Account) bool { return !account.IsActive })
	ids, names := make([]api.AccountId, len(accounts)), map[api.AccountId]string{}
	for i, account := range accounts {
		ids[i], names[account.Id] = account.Id, account.Address()
	}
	a.mu.Lock()
	j.total, j.names = len(ids), names
	a.mu.Unlock()
	if len(ids) == 0 {
		return nil
	}
	progress := make(chan api.ProgressAccounts)
	seen := make(chan struct{})
	go func() {
		defer close(seen)
		for p := range progress {
			a.mu.Lock()
			j.accounts = p.Accounts
			a.mu.Unlock()
		}
	}()
	defer func() { close(progress); <-seen }()
	if err := a.s.service.RotateAccountKeys(ctx, nobody{}, progress, keyType, ids...); err != nil {
		return err
	}
	return ctx.Err()
}

// nobody is there to answer the questions of a job.
type nobody struct{}

// nobody implements [api.UserRequester]
var _ api.UserRequester = nobody{}

// RequestText implements [api.UserRequester].
func (nobody) RequestText(fmt.Stringer) string { return "" }

// RequestChoice implements [api.UserRequester].
func (nobody) RequestChoice(fmt.Stringer, []fmt.Stringer) int { return -1 }
