// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// lessor records leases and loses the first one when told to.
type lessor struct {
	client.Client
	mu    sync.Mutex
	next  client.LeaseId
	lost  bool
	calls []string
}

func (l *lessor) record(call string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, call)
}

func (l *lessor) LeaseRecord(context.Context, client.Record) (client.LeaseId, error) {
	l.record("lease")
	l.next++
	return l.next, nil
}

func (l *lessor) RenewLease(_ context.Context, id client.LeaseId) error {
	l.record("renew")
	if l.lost && id == 1 {
		return client.ErrLeaseLost
	}
	return nil
}

func (l *lessor) ReleaseLease(ctx context.Context, id client.LeaseId) {
	if ctx.Err() == nil && id == l.next {
		l.record("release")
	}
}

func (l *lessor) GetAccount(_ context.Context, id client.AccountId) (client.Account, error) {
	if id != 1 {
		return client.Account{}, errors.New("gone")
	}
	return client.Account{Id: id, Host: "now"}, nil
}

func TestHoldRenewsUntilReleased(t *testing.T) {
	for _, lost := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			l := &lessor{lost: lost}
			a, release, err := client.HoldAccount(t.Context(), l, 1)
			if err != nil || a.Host != "now" {
				t.Fatalf("%v, %v", a, err)
			}
			time.Sleep(client.LeaseTTL + time.Second)
			release()
			release()
			synctest.Wait()
			want := []string{"lease", "renew", "renew", "renew", "release"}
			if lost {
				want = []string{"lease", "renew", "lease", "renew", "renew", "release"}
			}
			if !slices.Equal(l.calls, want) {
				t.Errorf("lost %v: calls %q, want %q", lost, l.calls, want)
			}
		})
	}
}

func TestHoldEndsWithItsContextAndOnErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &lessor{}
		if _, _, err := client.HoldAccount(t.Context(), l, 2); err == nil {
			t.Fatal("a missing account was held")
		}
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		if _, _, err := client.HoldAccount(ctx, l, 1); err != nil {
			t.Fatal(err)
		}
		cancel()
		synctest.Wait()
		if want := []string{"lease", "release", "lease", "release"}; !slices.Equal(l.calls, want) {
			t.Errorf("calls %q, want %q", l.calls, want)
		}
	})
}
