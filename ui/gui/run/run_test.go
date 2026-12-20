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
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

func testWindow(t *testing.T) *gg.Window {
	t.Helper()
	i18n.SetLang("en")
	// cleanups run last first: the window's cleanup cancels the operations
	t.Cleanup(Wait)
	return gg.NewTestWindow(t, gg.WindowCfg{OnInit: func(w *gg.Window) {
		w.SetView(func(*gg.Window) gg.View { return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill}) })
	}})
}

// pump runs frames until cond holds.
func pump(t *testing.T, w *gg.Window, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out; showing %v", w.EffectiveIDs())
		}
		w.FrameFn()
		time.Sleep(time.Millisecond)
	}
}

func shown(w *gg.Window, leaf string) bool { return len(w.ResolveID(leaf)) > 0 }

// id is the effective ID of the one control called leaf.
func id(t *testing.T, w *gg.Window, leaf string) string {
	t.Helper()
	ids := w.ResolveID(leaf)
	if len(ids) != 1 {
		t.Fatalf("%s: %v", leaf, ids)
	}
	return ids[0]
}

func click(t *testing.T, w *gg.Window, leaf string) {
	t.Helper()
	if err := w.TestClick(id(t, w, leaf)); err != nil {
		t.Fatalf("click %s: %v", leaf, err)
	}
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
	pump(t, w, func() bool { return shown(w, AnswerID) })
	if err := w.TestType(id(t, w, AnswerID), "secret"); err != nil {
		t.Fatal(err)
	}
	click(t, w, SubmitID)
	pump(t, w, func() bool { return result != nil })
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
	pump(t, w, func() bool { return shown(w, CloseID) })
	if !strings.Contains(texts(w), "no route to host") || !strings.Contains(texts(w), "1 of 1 accounts failed") {
		t.Fatalf("error not shown:\n%s", texts(w))
	}
	click(t, w, CloseID)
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
	pump(t, w, func() bool { return shown(w, CancelID) })
	click(t, w, CancelID)
	pump(t, w, func() bool { return shown(w, CloseID) })
	click(t, w, CloseID)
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
	pump(t, w, func() bool { return shown(w, ChoiceID(1)) })
	click(t, w, ChoiceID(1))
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
	pump(t, w, func() bool { return shown(w, ChoiceID(0)) })
	if err := w.TestKey(id(t, w, ChoiceID(0)), gg.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if v := <-got; v != -1 {
		t.Fatalf("choice %d", v)
	}
	pump(t, w, func() bool { return shown(w, CloseID) })
}

// texts joins the texts of the current frame.
func texts(w *gg.Window) string {
	var b strings.Builder
	var walk func(l *gg.Layout)
	walk = func(l *gg.Layout) {
		if l.Shape != nil && l.Shape.TC != nil {
			b.WriteString(l.Shape.TC.Text)
			b.WriteByte('\n')
		}
		for i := range l.Children {
			walk(&l.Children[i])
		}
	}
	walk(w.TestRender(nil))
	return b.String()
}
