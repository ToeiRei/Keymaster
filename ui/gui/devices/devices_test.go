// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package devices

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

type fake struct {
	client.Client
	undone   chan time.Duration
	password chan string
}

func (f *fake) ListDevices(context.Context) ([]client.Device, error) {
	return []client.Device{{Id: 4, Name: "phone", Locked: true}, {Id: 5, Name: "old", Removed: true}}, nil
}

func (f *fake) PreviewRollback(context.Context, client.DeviceId, time.Duration) (client.Rollback, error) {
	return client.Rollback{Undone: []client.AuditChange{{Record: client.Record{Kind: client.AccountRecord, Id: 1}, Field: "host", Before: "evil", After: "good"}}}, nil
}

func (f *fake) RollbackDevice(_ context.Context, _ client.DeviceId, within time.Duration) (client.Rollback, error) {
	f.undone <- within
	return client.Rollback{Undone: make([]client.AuditChange, 1)}, nil
}

func (f *fake) SetServerPassword(_ context.Context, password string) error {
	f.password <- password
	return nil
}

func shown(t *testing.T, f *fake) (*Page, *gg.Window) {
	p := New(f)
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		body := p.View(w)
		return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Content: append(p.Actions(w), body)})
	})
	kittest.Pump(t, w, func() bool { return p.list.Loaded() })
	return p, w
}

func TestRollback(t *testing.T) {
	f := &fake{mock.NewClient(), make(chan time.Duration, 1), make(chan string, 1)}
	p, w := shown(t, f)
	p.rollback(w, p.list.All()[0])
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "good") })
	kittest.Click(t, w, stage.SegmentID(SpanID, "2"))
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "evil") })
	if len(f.undone) != 0 {
		t.Fatal("undone before asking")
	}
	// disabled until the preview of the new span is there
	kittest.Pump(t, w, func() bool { return w.TestClick(kittest.ID(t, w, UndoID)) == nil })
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), i18n.T("devices.rollback_done", 1)) })
	if d := <-f.undone; d != 2*time.Hour {
		t.Errorf("undid %v", d)
	}
}

// late is a client whose rollback waits for a word and then may fail.
type late struct {
	*fake
	begun, end chan struct{}
	err        error
}

func (l *late) RollbackDevice(context.Context, client.DeviceId, time.Duration) (client.Rollback, error) {
	close(l.begun)
	<-l.end
	return client.Rollback{Undone: make([]client.AuditChange, 1)}, l.err
}

// Leaving the dialog does not stop what runs, so what comes of it is told.
func TestWhatARollbackCameToIsToldAfterItsDialogIsClosed(t *testing.T) {
	for want, err := range map[string]error{"no space left": errors.New("no space left"), "": nil} {
		l := &late{&fake{mock.NewClient(), make(chan time.Duration, 1), make(chan string, 1)}, make(chan struct{}), make(chan struct{}), err}
		if want == "" {
			want = i18n.T("devices.rollback_done", 1)
		}
		p := New(l)
		w := kittest.Window(t, nil, func(w *gg.Window) gg.View { return kit.Leaving(w, p.View(w)) })
		kittest.Pump(t, w, func() bool { return p.list.Loaded() })
		p.rollback(w, p.list.All()[0])
		kittest.Pump(t, w, func() bool { return kittest.Shown(w, UndoID) && w.TestClick(kittest.ID(t, w, UndoID)) == nil })
		<-l.begun
		kittest.Click(t, w, CancelID)
		w.TestRender(nil)
		if w.DialogIsVisible() {
			t.Fatal("still open")
		}
		close(l.end)
		kittest.Pump(t, w, func() bool { return w.DialogIsVisible() && strings.Contains(kittest.Texts(w), want) })
	}
}

func TestPassword(t *testing.T) {
	f := &fake{mock.NewClient(), make(chan time.Duration, 1), make(chan string, 1)}
	_, w := shown(t, f)
	kittest.Click(t, w, ServerID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, PasswordID) })
	kittest.Click(t, w, PasswordID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, NewID) })
	kittest.Type(t, w, NewID, "correct horse")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), i18n.T("devices.password_differs")) })
	kittest.Type(t, w, AgainID, "correct horse")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return len(f.password) == 1 && !w.DialogIsVisible() })
}

// Only what fits the state of a device is offered.
func TestMenuFitsTheState(t *testing.T) {
	f := &fake{mock.NewClient(), nil, nil}
	p, w := shown(t, f)
	p.list.Table().Select("4")
	w.TestRender(nil)
	if !kittest.Shown(w, UnlockID) {
		t.Error("a locked device cannot be unlocked")
	}
	p.list.Table().Select("5")
	w.TestRender(nil)
	if kittest.Shown(w, UnlockID) || kittest.Shown(w, RemoveID) || !kittest.Shown(w, RollbackID) {
		t.Errorf("a removed device offers the wrong actions")
	}
}

// What one types in another dialog is not lost for the outcome, and that of
// another database says which one it was.
func TestTheOutcomeOfARollbackWaits(t *testing.T) {
	for _, elsewhere := range []bool{false, true} {
		for _, err := range []error{nil, errors.New("no space left")} {
			want := i18n.T("devices.rollback_done", 1)
			if err != nil {
				want = err.Error()
			}
			l := &late{&fake{mock.NewClient(), make(chan time.Duration, 1), make(chan string, 1)}, make(chan struct{}), make(chan struct{}), err}
			p := New(l)
			database := "one"
			w := kittest.Window(t, nil, func(w *gg.Window) gg.View { kit.UseDatabase(w, database); return kit.Leaving(w, p.View(w)) })
			kittest.Pump(t, w, func() bool { return p.list.Loaded() })
			p.rollback(w, p.list.All()[0])
			kittest.Pump(t, w, func() bool { return kittest.Shown(w, UndoID) && w.TestClick(kittest.ID(t, w, UndoID)) == nil })
			<-l.begun
			kittest.Click(t, w, CancelID)
			if elsewhere {
				database = "two"
			}
			w.TestRender(nil)
			kit.Message(w, "A form", "half filled in")
			w.TestRender(nil)
			close(l.end)
			kittest.Pump(t, w, func() bool { return kit.Waits(w) })
			w.FrameFn()
			w.TestRender(nil)
			if s := kittest.Texts(w); !strings.Contains(s, "half filled in") {
				t.Fatalf("the form is gone:\n%s", s)
			}
			w.DialogDismiss()
			kittest.Pump(t, w, func() bool { return w.DialogIsVisible() && strings.Contains(kittest.Texts(w), want) })
			if strings.Contains(kittest.Texts(w), "· one") != elsewhere {
				t.Errorf("elsewhere %v, but says\n%s", elsewhere, kittest.Texts(w))
			}
		}
	}
}
