// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests the host dialog: failures, retrying, cancelling and where
// the way broke.

package run

import (
	"context"
	"errors"
	"strings"
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

func openHost(t *testing.T, w *gg.Window, op client.SingleOperation, closed func(*gg.Window, Result)) {
	t.Helper()
	was := atLeast
	atLeast = 0
	t.Cleanup(func() { atLeast = was })
	OpenHost(w, Host{Title: "Test host", Name: "root@alpha", Done: "All as before.", Op: op, Closed: closed,
		Found: func() []client.HostInfo {
			return []client.HostInfo{{Label: i18n.RawText("Server"), Value: i18n.RawText("OpenSSH 9.2")}}
		}})
}

// A failure is told in plain words; what the network said is there on demand,
// and one can try again without starting over.
func TestAHostThatFailsCanBeTriedAgain(t *testing.T) {
	w := testWindow(t)
	tries, closes := 0, 0
	openHost(t, w, func(context.Context, client.UserRequester, chan<- client.ProgressAccount) error {
		if tries++; tries == 1 {
			return errors.New("lookup alpha: no such host")
		}
		return nil
	}, func(*gg.Window, Result) { closes++ })
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, AgainID) })
	text := kittest.Texts(w)
	if !strings.Contains(text, i18n.T("gui.failure.name")) || strings.Contains(text, "no such host") || strings.Contains(text, "1 of 1") {
		t.Fatalf("after a failure:\n%s", text)
	}
	kittest.Click(t, w, DetailsID)
	w.TestRender(nil)
	if text := kittest.Texts(w); !strings.Contains(text, "no such host") {
		t.Fatalf("no details:\n%s", text)
	}
	kittest.Click(t, w, AgainID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), i18n.T("gui.way.works")) })
	if text := kittest.Texts(w); !strings.Contains(text, "OpenSSH 9.2") || !strings.Contains(text, "All as before.") {
		t.Fatalf("after a success:\n%s", text)
	}
	kittest.Click(t, w, CloseID)
	if closes != 1 || w.DialogIsVisible() {
		t.Fatalf("closed %d times, dialog %v", closes, w.DialogIsVisible())
	}
}

// What a host test leaves to check is never hidden behind a kind of failure.
func TestAFailureWithMoreToSayIsShownWhole(t *testing.T) {
	w := testWindow(t)
	openHost(t, w, func(context.Context, client.UserRequester, chan<- client.ProgressAccount) error {
		return i18n.WrapError(errors.New("i/o timeout"), "errors.connector.probe_restore")
	}, nil)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, AgainID) })
	if text := strings.Join(strings.Fields(kittest.Texts(w)), " "); !strings.Contains(text, "check the file") || strings.Contains(text, i18n.T("gui.failure.timeout")) {
		t.Fatalf("after a test that left something:\n%s", text)
	}
}

func TestCancellingAHost(t *testing.T) {
	w := testWindow(t)
	var result *Result
	openHost(t, w, func(ctx context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount) error {
		<-ctx.Done()
		return ctx.Err()
	}, func(_ *gg.Window, r Result) { result = &r })
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, CancelID) })
	kittest.Click(t, w, CancelID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, CloseID) })
	if text := kittest.Texts(w); !strings.Contains(text, i18n.T("deploy.op_cancelled")) {
		t.Fatalf("after cancelling:\n%s", text)
	}
	kittest.Click(t, w, CloseID)
	if result == nil || !result.Cancelled {
		t.Fatalf("result %+v", result)
	}
}

func TestTheWayEndsWhereItBroke(t *testing.T) {
	for failure, step := range map[client.Failure]int{client.FailureName: 1, client.FailureTimeout: 2, client.FailureRoute: 2,
		client.FailureRefused: 3, client.FailureHostKey: 3, client.FailureLogin: 4, client.FailureOther: 0} {
		if way := WayTo(failure); way.Broken != step || step > 0 && way.Icon == "" {
			t.Errorf("%s: %+v", failure, way)
		}
	}
}
