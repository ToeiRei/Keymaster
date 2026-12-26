// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/i18n"
)

func TestEachRunsAllAndKeepsErrors(t *testing.T) {
	boom := errors.New("boom")
	op := Each(func(_ context.Context, _ UserRequester, pc chan<- ProgressAccount, id AccountId) error {
		pc <- ProgressAccount{0.5, i18n.RawText("working")}
		if id == 2 {
			return boom
		}
		return nil
	})
	pc := make(chan ProgressAccounts)
	errc := make(chan error, 1)
	go func() { errc <- op(context.Background(), nil, pc, 1, 2, 3); close(pc) }()
	var last ProgressAccounts
	for p := range pc {
		last = p
	}
	if err := <-errc; err != nil {
		t.Fatalf("a failed account must not fail the run: %v", err)
	}
	for id, want := range map[AccountId]error{1: nil, 2: boom, 3: nil} {
		p := last.Accounts[id]
		if p == nil || !errors.Is(p.Err, want) && p.Err != want || p.Progress != 1 {
			t.Fatalf("account %d: %+v", id, p)
		}
	}
}

func TestEachStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var ran []AccountId
	op := Each(func(ctx context.Context, _ UserRequester, _ chan<- ProgressAccount, id AccountId) error {
		ran = append(ran, id)
		cancel()
		return ctx.Err()
	})
	pc := make(chan ProgressAccounts)
	go func() {
		for range pc {
		}
	}()
	err := op(ctx, nil, pc, 1, 2)
	close(pc)
	if !errors.Is(err, context.Canceled) || len(ran) != 1 {
		t.Fatalf("err %v, ran %v", err, ran)
	}
}

func TestAsOperationReportsTargetZero(t *testing.T) {
	op := AsOperation(func(_ context.Context, _ UserRequester, pc chan<- ProgressAccount) error {
		pc <- ProgressAccount{0.5, i18n.RawText("halfway")}
		return nil
	})
	pc := make(chan ProgressAccounts, 1)
	if err := op(context.Background(), nil, pc, 7); err != nil {
		t.Fatal(err)
	}
	if p := (<-pc).Accounts[0]; p == nil || p.Progress != 0.5 {
		t.Fatalf("progress %+v", p)
	}
}

// Aborted says whether the cancel took effect, not whether it was asked for.
func TestAbortedOnlyWhenRunFailed(t *testing.T) {
	failed := ProgressAccounts{map[AccountId]*ProgressAccountWithError{1: {Err: context.Canceled}}}
	for _, tc := range []struct {
		name      string
		err       error
		cancelled bool
		last      ProgressAccounts
		want      bool
	}{
		{"completed", nil, false, ProgressAccounts{}, false},
		{"completed despite cancel", nil, true, ProgressAccounts{}, false},
		{"failed", errors.New("no route"), false, ProgressAccounts{}, false},
		{"cancelled", errors.New("connection closed"), true, ProgressAccounts{}, true},
		{"context cancelled", context.Canceled, false, ProgressAccounts{}, true},
		{"target cancelled", nil, true, failed, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Aborted(tc.err, tc.cancelled, tc.last); got != tc.want {
				t.Fatalf("aborted %v, want %v", got, tc.want)
			}
		})
	}
}

// Failed holds the accounts that failed, not those a cancel stopped.
func TestFailedLeavesOutCancelled(t *testing.T) {
	p := ProgressAccounts{map[AccountId]*ProgressAccountWithError{
		1: {Err: errors.New("no route")},
		2: {Err: context.Canceled},
		3: {},
	}}
	if got := p.Failed(); !slices.Equal(got, []AccountId{1}) {
		t.Fatalf("failed %v", got)
	}
	if p.Errors() != 2 {
		t.Fatalf("errors %d", p.Errors())
	}
}
