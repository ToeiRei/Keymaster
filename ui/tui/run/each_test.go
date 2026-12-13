// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package run

import (
	"context"
	"errors"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

func TestEachRunsAllAndKeepsErrors(t *testing.T) {
	boom := errors.New("boom")
	op := Each(func(_ context.Context, _ client.UserRequester, pc chan<- client.ProgressAccount, id client.AccountId) error {
		pc <- client.ProgressAccount{0.5, i18n.RawText("working")}
		if id == 2 {
			return boom
		}
		return nil
	})
	pc := make(chan client.ProgressAccounts)
	errc := make(chan error, 1)
	go func() { errc <- op(context.Background(), nil, pc, 1, 2, 3); close(pc) }()
	var last client.ProgressAccounts
	for p := range pc {
		last = p
	}
	if err := <-errc; err != nil {
		t.Fatalf("a failed account must not fail the run: %v", err)
	}
	for id, want := range map[client.AccountId]error{1: nil, 2: boom, 3: nil} {
		p := last.Accounts[id]
		if p == nil || !errors.Is(p.Err, want) && p.Err != want || p.Progress != 1 {
			t.Fatalf("account %d: %+v", id, p)
		}
	}
}

func TestEachStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var ran []client.AccountId
	op := Each(func(ctx context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount, id client.AccountId) error {
		ran = append(ran, id)
		cancel()
		return ctx.Err()
	})
	pc := make(chan client.ProgressAccounts)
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
