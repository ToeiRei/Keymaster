// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package run

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
)

func TestSingleClosesWithResult(t *testing.T) {
	var result Result
	done := false
	i18n.SetLang("en")
	btn := widget.NewButtons(widget.Button{Label: i18n.RawText("go"), Press: func(c *kit.Ctx) tea.Cmd {
		op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
			pc <- client.ProgressAccount{0.5, i18n.RawText("halfway")}
			if ur.RequestText(i18n.RawText("Password?")) != "secret" {
				return errors.New("wrong password")
			}
			return nil
		}
		OpenSingle(c, i18n.RawText("Working"), "root@alpha", op, func(r Result) tea.Cmd { result, done = r, true; return nil })
		return nil
	}})
	h := kittest.New(t, btn)
	h.Send(tea.WindowSizeMsg{Width: 100, Height: 30})
	h.Press("enter")
	h.Settle()
	if s := ansi.Strip(h.View()); !strings.Contains(s, "Password?") || !strings.Contains(s, "root@alpha") {
		t.Fatalf("question or target missing:\n%s", s)
	}
	h.Type("secret")
	h.Press("ctrl+s")
	h.Settle()
	if !done || result.Err != nil || result.Cancelled {
		t.Fatalf("done %v, result %+v", done, result)
	}
	if s := ansi.Strip(h.View()); strings.Contains(s, "Working") {
		t.Fatalf("popup still open:\n%s", s)
	}
}

// Cancelled says whether the cancel took effect, not whether it was asked for.
func TestCancelledOnlyWhenRunFailed(t *testing.T) {
	failed := client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{1: {Err: context.Canceled}}}
	for _, tc := range []struct {
		name string
		run  *Run
		want bool
	}{
		{"completed", &Run{}, false},
		{"completed despite cancel", &Run{cancelled: true}, false},
		{"failed", &Run{err: errors.New("no route")}, false},
		{"cancelled", &Run{cancelled: true, err: errors.New("connection closed")}, true},
		{"context cancelled", &Run{err: context.Canceled}, true},
		{"target cancelled", &Run{cancelled: true, last: failed}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.run.result().Cancelled; got != tc.want {
				t.Fatalf("cancelled %v, want %v", got, tc.want)
			}
		})
	}
}

// Failed holds the accounts that failed, not those a cancel stopped.
func TestFailedLeavesOutCancelled(t *testing.T) {
	r := &Run{cancelled: true, last: client.ProgressAccounts{Accounts: map[client.AccountId]*client.ProgressAccountWithError{
		1: {Err: errors.New("no route")},
		2: {Err: context.Canceled},
		3: {},
	}}}
	if got := r.result().Failed; !slices.Equal(got, []client.AccountId{1}) {
		t.Fatalf("failed %v", got)
	}
}

// After a failure enter shows the error; tab reaches the Ok button.
func TestFailureDetailsThenTabToOk(t *testing.T) {
	i18n.SetLang("en")
	closed := false
	btn := widget.NewButtons(widget.Button{Label: i18n.RawText("go"), Press: func(c *kit.Ctx) tea.Cmd {
		op := client.Each(func(context.Context, client.UserRequester, chan<- client.ProgressAccount, client.AccountId) error {
			return errors.New("no route to host")
		})
		Open(c, i18n.RawText("Working"), op, []client.Account{{Id: 1, Username: "root", Host: "alpha"}}, func(Result) tea.Cmd { closed = true; return nil })
		return nil
	}})
	h := kittest.New(t, btn)
	h.Send(tea.WindowSizeMsg{Width: 100, Height: 30})
	h.Press("enter")
	h.Settle()
	h.Press("enter")
	if s := ansi.Strip(h.View()); h.App.Layers() != 2 || !strings.Contains(s, "no route to host") {
		t.Fatalf("details not shown:\n%s", s)
	}
	h.Press("enter")
	h.Press("tab")
	h.Press("enter")
	h.Settle()
	if !closed || h.App.Layers() != 0 {
		t.Fatalf("Ok should close: closed %v layers %d", closed, h.App.Layers())
	}
}
