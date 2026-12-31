// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package run

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func testWindow(t *testing.T) *gg.Window {
	return kittest.Window(t, nil, func(*gg.Window) gg.View { return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill}) })
}

func TestSingleAsksAndClosesWithResult(t *testing.T) {
	w := testWindow(t)
	var result *Result
	OpenSingle(w, "Working", "root@alpha", func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		pc <- client.ProgressAccount{0.5, i18n.RawText("halfway")}
		if ur.RequestText(i18n.RawText("Password?")) != "secret" {
			return errors.New("wrong password")
		}
		return nil
	}, func(_ *gg.Window, r Result) { result = &r })
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, AnswerID) })
	kittest.Type(t, w, AnswerID, "secret")
	kittest.Click(t, w, SubmitID)
	kittest.Pump(t, w, func() bool { return result != nil })
	if result.Err != nil || result.Cancelled || w.DialogIsVisible() {
		t.Fatalf("result %+v, dialog %v", *result, w.DialogIsVisible())
	}
}

func TestFailureShowsErrorAndOkCloses(t *testing.T) {
	w := testWindow(t)
	var result *Result
	op := client.Each(func(context.Context, client.UserRequester, chan<- client.ProgressAccount, client.AccountId) error {
		return errors.New("no route to host")
	})
	Open(w, "Working", op, []client.Account{{Id: 1, Username: "root", Host: "alpha"}}, func(_ *gg.Window, r Result) { result = &r })
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, CloseID) })
	if !strings.Contains(kittest.Texts(w), "no route to host") || !strings.Contains(kittest.Texts(w), "1 of 1 accounts failed") {
		t.Fatalf("error not shown:\n%s", kittest.Texts(w))
	}
	kittest.Click(t, w, CloseID)
	if result == nil || !slices.Equal(result.Failed, []client.AccountId{1}) || w.DialogIsVisible() {
		t.Fatalf("result %+v, dialog %v", result, w.DialogIsVisible())
	}
}

func TestCancelStopsTheRun(t *testing.T) {
	w := testWindow(t)
	var result *Result
	started := make(chan struct{})
	op := func(ctx context.Context, _ client.UserRequester, _ chan<- client.ProgressAccounts, _ ...client.AccountId) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	Open(w, "Working", op, []client.Account{{Id: 1}}, func(_ *gg.Window, r Result) { result = &r })
	<-started
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, CancelID) })
	kittest.Click(t, w, CancelID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, CloseID) })
	kittest.Click(t, w, CloseID)
	if result == nil || !result.Cancelled {
		t.Fatalf("result %+v", result)
	}
}

func TestChoiceReplies(t *testing.T) {
	w := testWindow(t)
	got := make(chan int, 1)
	op := func(_ context.Context, ur client.UserRequester, _ chan<- client.ProgressAccounts, _ ...client.AccountId) error {
		got <- ur.RequestChoice(i18n.RawText("Trust host?"), []fmt.Stringer{i18n.RawText("Once"), i18n.RawText("Always")})
		return nil
	}
	Open(w, "Working", op, []client.Account{{Id: 1}}, nil)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ChoiceID(1)) })
	kittest.Click(t, w, ChoiceID(1))
	if v := <-got; v != 1 {
		t.Fatalf("choice %d", v)
	}
}

// Esc aborts the question with the sentinel, not the whole dialog.
func TestEscapeAbortsQuestion(t *testing.T) {
	w := testWindow(t)
	got := make(chan int, 1)
	op := func(_ context.Context, ur client.UserRequester, _ chan<- client.ProgressAccounts, _ ...client.AccountId) error {
		got <- ur.RequestChoice(i18n.RawText("Trust host?"), []fmt.Stringer{i18n.RawText("Once")})
		return nil
	}
	Open(w, "Working", op, []client.Account{{Id: 1}}, nil)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ChoiceID(0)) })
	kittest.Key(t, w, ChoiceID(0), gg.KeyEscape)
	if v := <-got; v != -1 {
		t.Fatalf("choice %d", v)
	}
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, CloseID) })
}

// A run in the background opens a dialog for its questions only.
func TestBackgroundAsksOnly(t *testing.T) {
	w := testWindow(t)
	first, second := make(chan int, 1), make(chan int, 1)
	next := make(chan struct{})
	op := func(ctx context.Context, ur client.UserRequester, _ chan<- client.ProgressAccounts, _ ...client.AccountId) error {
		options := []fmt.Stringer{i18n.RawText("Once"), i18n.RawText("Always")}
		first <- ur.RequestChoice(i18n.RawText("Trust alpha?"), options)
		<-next
		second <- ur.RequestChoice(i18n.RawText("Trust beta?"), options)
		return ctx.Err()
	}
	var result *Result
	cancel := Background(w, "Working", op, []client.AccountId{1}, func(*gg.Window, client.ProgressAccounts) {}, func(_ *gg.Window, r Result) { result = &r })
	w.TestRender(nil)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ChoiceID(1)) })
	if !strings.Contains(kittest.Texts(w), "Trust alpha?") {
		t.Fatal("question not shown")
	}
	kittest.Click(t, w, ChoiceID(1))
	if v := <-first; v != 1 || w.DialogIsVisible() {
		t.Fatalf("choice %d, dialog %v", v, w.DialogIsVisible())
	}
	close(next)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, ChoiceID(0)) })
	cancel()
	if v := <-second; v != -1 {
		t.Fatalf("choice %d after cancelling", v)
	}
	kittest.Pump(t, w, func() bool { return result != nil })
	if !result.Cancelled || w.DialogIsVisible() {
		t.Fatalf("result %+v, dialog %v", *result, w.DialogIsVisible())
	}
}

// A fingerprint is drawn in groups, and Enter does not trust a host.
func TestTheQuestionForAnUnknownHost(t *testing.T) {
	const print = "SHA256:abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ"
	for _, id := range []string{"connector.ssh.hostkey.unknown.question", "connector.ssh.hostkey.mismatch.question"} {
		w := testWindow(t)
		got := make(chan int, 1)
		op := func(_ context.Context, ur client.UserRequester, _ chan<- client.ProgressAccounts, _ ...client.AccountId) error {
			got <- ur.RequestChoice(i18n.Text(id, "host.example:22", print), []fmt.Stringer{i18n.Text("connector.ssh.hostkey.once"), i18n.Text("connector.ssh.hostkey.trust")})
			return nil
		}
		Background(w, "Connecting", op, []client.AccountId{1}, func(*gg.Window, client.ProgressAccounts) {}, func(*gg.Window, Result) {})
		kittest.Pump(t, w, func() bool { return kittest.Shown(w, ChoiceID(1)) })
		if s := kittest.Texts(w); !kittest.Shown(w, FingerprintID) || strings.Contains(s, print) || !strings.Contains(s, "host.example:22") || !strings.Contains(s, "abcd") {
			t.Errorf("%s:\n%s", id, s)
		}
		kittest.Key(t, w, CancelID, gg.KeyEnter)
		if v := <-got; v != -1 {
			t.Errorf("Enter chose %d", v)
		}
	}
}
