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
	shown    time.Time
	digest   string
	undone   chan time.Time
	password chan string
	locked   chan client.DeviceId
}

func newFake() *fake {
	return &fake{mock.NewClient(), time.Time{}, "seen", make(chan time.Time, 1), make(chan string, 1), make(chan client.DeviceId, 1)}
}

func (f *fake) LockDevice(_ context.Context, id client.DeviceId) error {
	f.locked <- id
	return nil
}

func (f *fake) ListDevices(context.Context) ([]client.Device, error) {
	return []client.Device{{Id: 4, Name: "phone", Locked: true}, {Id: 5, Name: "old", Removed: true}, {Id: 6, Name: "laptop"}}, nil
}

func (f *fake) PreviewRollback(_ context.Context, _ client.DeviceId, since time.Time) (client.Rollback, error) {
	f.shown = since
	return client.Rollback{Digest: f.digest, Undone: []client.AuditChange{{Record: client.Record{Kind: client.AccountRecord, Id: 1}, Field: "host", Before: "evil", After: "good"}}}, nil
}

func (f *fake) RollbackDevice(_ context.Context, _ client.DeviceId, since time.Time, digest string) (client.Rollback, error) {
	if digest != "seen" {
		f.digest = "seen"
		return client.Rollback{}, client.ErrRollbackChanged
	}
	f.undone <- since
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
	f := newFake()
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
	if since := <-f.undone; since != f.shown || time.Since(since) < 2*time.Hour || time.Since(since) > 3*time.Hour {
		t.Errorf("undid %v, showed %v", since, f.shown)
	}
}

// If something changed since the preview, nothing is undone until one has seen
// a new one.
func TestAnOutdatedPreviewIsLoadedAgain(t *testing.T) {
	f := newFake()
	f.digest = "outdated"
	p, w := shown(t, f)
	p.rollback(w, p.list.All()[0])
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, UndoID) && w.TestClick(kittest.ID(t, w, UndoID)) == nil })
	kittest.Pump(t, w, func() bool {
		return strings.Contains(strings.ReplaceAll(kittest.Texts(w), "\n", " "), i18n.T("gui.devices.rollback_changed"))
	})
	if len(f.undone) != 0 {
		t.Fatal("undone what the preview did not show")
	}
	kittest.Pump(t, w, func() bool { return w.TestClick(kittest.ID(t, w, UndoID)) == nil })
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), i18n.T("devices.rollback_done", 1)) })
	if since := <-f.undone; since != f.shown {
		t.Errorf("undid %v, showed %v", since, f.shown)
	}
}

// late is a client whose rollback waits for a word and then may fail.
type late struct {
	*fake
	begun, end chan struct{}
	err        error
}

func (l *late) RollbackDevice(context.Context, client.DeviceId, time.Time, string) (client.Rollback, error) {
	close(l.begun)
	<-l.end
	return client.Rollback{Undone: make([]client.AuditChange, 1)}, l.err
}

// Leaving the dialog does not stop what runs, so what comes of it is told.
func TestWhatARollbackCameToIsToldAfterItsDialogIsClosed(t *testing.T) {
	for want, err := range map[string]error{"no space left": errors.New("no space left"), "": nil} {
		l := &late{newFake(), make(chan struct{}), make(chan struct{}), err}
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
	f := newFake()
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
	f := newFake()
	p, w := shown(t, f)
	p.list.Table().Select("4")
	w.TestRender(nil)
	if !kittest.Shown(w, UnlockID) || kittest.Shown(w, LockID) {
		t.Error("a locked device cannot be unlocked, or can be locked")
	}
	p.list.Table().Select("5")
	w.TestRender(nil)
	if kittest.Shown(w, UnlockID) || kittest.Shown(w, LockID) || kittest.Shown(w, RemoveID) || !kittest.Shown(w, RollbackID) {
		t.Errorf("a removed device offers the wrong actions")
	}
	p.list.Table().Select("6")
	w.TestRender(nil)
	if kittest.Shown(w, UnlockID) {
		t.Error("an active device can be unlocked")
	}
	kittest.Click(t, w, LockID)
	kittest.Pump(t, w, func() bool { return len(f.locked) == 1 })
	if id := <-f.locked; id != 6 {
		t.Errorf("locked %v", id)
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
			l := &late{newFake(), make(chan struct{}), make(chan struct{}), err}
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
