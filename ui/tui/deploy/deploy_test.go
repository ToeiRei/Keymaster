// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package deploy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
)

type fake struct {
	mu    sync.Mutex
	lists int
	ran   []client.AccountId
	op    func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccounts, ids ...client.AccountId) error
}

func (f *fake) client() client.Client {
	accounts := []client.Account{{Id: 1, Username: "root", Host: "a", Tags: []string{"os:debian"}}, {Id: 2, Username: "deploy", Host: "b"}}
	run := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		f.mu.Lock()
		f.ran = ids
		f.mu.Unlock()
		return f.op(ctx, ur, pc, ids...)
	}
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.lists++
			return accounts, nil
		},
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return accounts[1:], nil },
		ListTags: func(context.Context) ([]client.Tag, error) {
			return []client.Tag{{Name: "os:debian", Accounts: 1}}, nil
		},
		DeployAccounts: run,
		VerifyAccounts: run,
	}))
}

func progress(ids []client.AccountId, percent float64, status string) client.ProgressAccounts {
	p := client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{}}
	for _, id := range ids {
		p.Accounts[id] = &client.ProgressAccountWithError{ProgressAccount: client.ProgressAccount{percent, i18n.RawText(status)}}
	}
	return p
}

func press(h *kittest.Harness, k string, n int) {
	for range n {
		h.Press(k)
	}
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func startPage(t *testing.T, kind Kind, f *fake) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	h := kittest.New(t, New(kind, f.client()))
	h.Settle()
	if !strings.Contains(screen(h), "1 accounts affected") {
		t.Fatalf("dirty count missing:\n%s", screen(h))
	}
	return h
}

func TestDeployAllWithQuestion(t *testing.T) {
	f := &fake{}
	f.op = func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		pc <- progress(ids, 0.5, "copying")
		if ur.RequestChoice(i18n.RawText("Trust the host key?"), []fmt.Stringer{i18n.RawText("Trust"), i18n.RawText("Reject")}) != 0 {
			return errors.New("rejected")
		}
		pc <- progress(ids, 1, "done")
		return nil
	}
	h := startPage(t, Deploy, f)
	h.Press("right") // all
	if !strings.Contains(screen(h), "2 accounts affected") {
		t.Fatalf("all count missing:\n%s", screen(h))
	}
	press(h, "down", 2)
	h.Press("enter") // start
	h.Settle()
	if h.App.Layers() != 2 || !strings.Contains(screen(h), "Trust the host key?") {
		t.Fatalf("question not asked: layers=%d\n%s", h.App.Layers(), screen(h))
	}
	h.Press("enter") // trust
	h.Settle()
	s := screen(h)
	if h.App.Layers() != 1 || !strings.Contains(s, "All 2 accounts succeeded") || !slices.Equal(slices.Sorted(slices.Values(f.ran)), []client.AccountId{1, 2}) {
		t.Fatalf("run not finished: layers=%d ran=%v\n%s", h.App.Layers(), f.ran, s)
	}
	lists := f.lists
	h.Press("enter") // on the first account, below its group
	h.Settle()
	if h.App.Layers() != 0 || f.lists != lists+1 {
		t.Fatalf("close should reload: layers=%d lists=%d->%d", h.App.Layers(), lists, f.lists)
	}
}

func TestDeployCancel(t *testing.T) {
	f := &fake{}
	f.op = func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		pc <- progress(ids, 0.1, "connecting")
		<-ctx.Done()
		return ctx.Err()
	}
	h := startPage(t, Deploy, f)
	press(h, "down", 2)
	h.Press("enter") // start, dirty only
	h.Settle()
	if !strings.Contains(screen(h), "connecting") {
		t.Fatalf("progress missing:\n%s", screen(h))
	}
	h.Press("esc")
	h.Settle()
	if s := screen(h); h.App.Layers() != 1 || !strings.Contains(s, "cancelled") || !slices.Equal(f.ran, []client.AccountId{2}) {
		t.Fatalf("cancel: layers=%d ran=%v\n%s", h.App.Layers(), f.ran, s)
	}
}

func TestDeployByTag(t *testing.T) {
	f := &fake{}
	f.op = func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccounts, ids ...client.AccountId) error {
		pc <- progress(ids, 1, "done")
		return nil
	}
	h := startPage(t, Deploy, f)
	h.Press("down")
	h.Type("OS:Debian")
	h.Press("enter")
	if !strings.Contains(screen(h), "0 accounts affected") {
		t.Fatalf("dirty accounts with the tag should be none:\n%s", screen(h))
	}
	h.Press("up")
	h.Press("right") // all
	if !strings.Contains(screen(h), "1 accounts affected") {
		t.Fatalf("all accounts with the tag should be one:\n%s", screen(h))
	}
	press(h, "down", 2)
	h.Press("enter") // start
	h.Settle()
	if !slices.Equal(f.ran, []client.AccountId{1}) {
		t.Fatalf("ran %v, want the tagged account\n%s", f.ran, screen(h))
	}
}

// The page has to take the accounts it reloads after a run, or it refuses to
// start another one.
func TestRunAgain(t *testing.T) {
	for _, kind := range []Kind{Deploy, Verify} {
		for _, cancel := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s cancel=%v", kind.title(), cancel), func(t *testing.T) {
				runs := 0
				f := &fake{}
				f.op = func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccounts, ids ...client.AccountId) error {
					f.mu.Lock()
					runs++
					f.mu.Unlock()
					if cancel {
						<-ctx.Done()
						return ctx.Err()
					}
					pc <- progress(ids, 1, "done")
					return nil
				}
				h := startPage(t, kind, f)
				press(h, "down", 2)
				for want := 1; want <= 3; want++ {
					h.Press("enter") // start
					h.Settle()
					f.mu.Lock()
					got := runs
					f.mu.Unlock()
					if got != want || h.App.Layers() != 1 {
						t.Fatalf("start %d: runs=%d layers=%d\n%s", want, got, h.App.Layers(), screen(h))
					}
					if cancel {
						h.Press("esc")
						h.Settle()
					}
					h.Press("esc") // close
					h.Settle()
				}
			})
		}
	}
}
