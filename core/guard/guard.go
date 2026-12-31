// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package guard keeps the callers of a [api.Service] out of each other's way:
// a record someone is editing takes no writes from others, and operations on
// hosts or on the whole database run alone. It keeps its locks in memory
// only, so none outlives the process.
package guard

import (
	"cmp"
	"context"
	"maps"
	"os"
	"os/user"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Service guards the service it wraps; reads pass through.
type Service struct {
	api.Service

	mu     sync.Mutex
	next   api.LeaseId
	leases map[api.LeaseId]*lease
	// running is the operation that keeps the database read-only, nil if none.
	running *operation
	// writes counts the changes being made now; idle, if an operation waits
	// for them, is closed after the last one.
	writes int
	idle   chan struct{}
}

// *[Service] implements [api.Service]
var _ api.Service = (*Service)(nil)

type lease struct {
	record  api.Record
	session string
	holder  string
	expires time.Time
}

type operation struct {
	name    string // the i18n id of its name
	holder  string
	session string
}

func (o *operation) busy() error {
	return i18n.WrapError(api.ErrBusy, "errors.client.database_busy", i18n.Text(o.name), o.holder)
}

// Wrap returns s with locks for its callers.
func Wrap(s api.Service) *Service {
	return &Service{Service: s, leases: map[api.LeaseId]*lease{}}
}

// holderOf names the caller for others.
func holderOf(ctx context.Context) string {
	actor, ok := api.ActorOf(ctx)
	if !ok {
		if u, err := user.Current(); err == nil {
			actor.User = u.Username
		}
		actor.Host, _ = os.Hostname()
	}
	return cmp.Or(actor.String(), "?")
}

// anyRecord stands for every record: a change to it runs into every lease.
var anyRecord = api.Record{}

// normalized is r as leases are compared: tags are written in any case.
func normalized(r api.Record) api.Record {
	if r.Kind == api.TagRecord {
		r.Name = strings.ToLower(strings.TrimSpace(r.Name))
	}
	return r
}

// taken fails if another caller has one of records; s.mu is held.
func (s *Service) taken(ctx context.Context, records []api.Record) error {
	session, now := api.SessionOf(ctx), time.Now()
	for id, l := range s.leases {
		if !now.Before(l.expires) {
			delete(s.leases, id)
			continue
		}
		if l.session == session {
			continue
		}
		for _, r := range records {
			if r == anyRecord || normalized(r) == l.record {
				return i18n.WrapError(api.ErrBusy, "errors.client.record_busy", l.record.Label(), l.holder)
			}
		}
	}
	return nil
}

// write admits a change to records; call done after it.
func (s *Service) write(ctx context.Context, records ...api.Record) (done func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != nil {
		return nil, s.running.busy()
	}
	if err := s.taken(ctx, records); err != nil {
		return nil, err
	}
	s.writes++
	return s.written, nil
}

func (s *Service) written() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writes--
	if s.writes == 0 && s.idle != nil {
		close(s.idle)
		s.idle = nil
	}
}

// operate makes the database read-only for the operation called name, which
// changes records, once the changes being made now are through; call done
// after it.
func (s *Service) operate(ctx context.Context, name string, records ...api.Record) (done func(), err error) {
	s.mu.Lock()
	if s.running != nil {
		defer s.mu.Unlock()
		return nil, s.running.busy()
	}
	if err := s.taken(ctx, records); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.running = &operation{name, holderOf(ctx), api.SessionOf(ctx)}
	var idle chan struct{}
	if s.writes > 0 {
		idle = make(chan struct{})
		s.idle = idle
	}
	s.mu.Unlock()

	if idle != nil {
		select {
		case <-idle:
		case <-ctx.Done():
			s.operated()
			return nil, ctx.Err()
		}
	}
	return s.operated, nil
}

func (s *Service) operated() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running, s.idle = nil, nil
}

// LeaseRecord implements [api.Service].
func (s *Service) LeaseRecord(ctx context.Context, record api.Record) (api.LeaseId, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.taken(ctx, []api.Record{record}); err != nil {
		return 0, err
	}
	s.next++
	s.leases[s.next] = &lease{normalized(record), api.SessionOf(ctx), holderOf(ctx), time.Now().Add(api.LeaseTTL)}
	return s.next, nil
}

// own returns the caller's lease id, nil if it has none such; s.mu is held.
func (s *Service) own(ctx context.Context, id api.LeaseId) *lease {
	if l := s.leases[id]; l != nil && l.session == api.SessionOf(ctx) {
		return l
	}
	return nil
}

// RenewLease implements [api.Service].
func (s *Service) RenewLease(ctx context.Context, id api.LeaseId) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.own(ctx, id)
	if l == nil || !time.Now().Before(l.expires) {
		return api.ErrLeaseLost
	}
	l.expires = time.Now().Add(api.LeaseTTL)
	return nil
}

// ReleaseLease implements [api.Service].
func (s *Service) ReleaseLease(ctx context.Context, id api.LeaseId) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.own(ctx, id) != nil {
		delete(s.leases, id)
	}
}

// *[Service] implements [api.LockKeeper]
var _ api.LockKeeper = (*Service)(nil)

// Locks implements [api.LockKeeper].
func (s *Service) Locks() []api.Lock {
	s.mu.Lock()
	defer s.mu.Unlock()
	var locks []api.Lock
	if o := s.running; o != nil {
		locks = append(locks, api.Lock{Operation: o.name, Holder: o.holder, Session: o.session})
	}
	now := time.Now()
	for _, id := range slices.Sorted(maps.Keys(s.leases)) {
		if l := s.leases[id]; now.Before(l.expires) {
			locks = append(locks, api.Lock{Lease: id, Record: l.record, Holder: l.holder, Session: l.session, Expires: l.expires})
		}
	}
	return locks
}

// Operate implements [api.LockKeeper].
func (s *Service) Operate(ctx context.Context, name string) (done func(), err error) {
	return s.operate(ctx, name)
}

// BreakLease implements [api.LockKeeper].
func (s *Service) BreakLease(id api.LeaseId) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.leases, id)
}

// *[Service] implements [api.SessionEnder]
var _ api.SessionEnder = (*Service)(nil)

// EndSession ends the leases of a frontend that is gone.
func (s *Service) EndSession(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, l := range s.leases {
		if l.session == session {
			delete(s.leases, id)
		}
	}
}
