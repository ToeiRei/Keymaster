// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package devices

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

type fake struct {
	client.Client
	shown    time.Time
	undone   chan time.Time
	password chan string
}

func (f *fake) ListDevices(context.Context) ([]client.Device, error) {
	return []client.Device{{Id: 4, Name: "phone", Locked: true}}, nil
}

func (f *fake) PreviewRollback(_ context.Context, _ client.DeviceId, since time.Time) (client.Rollback, error) {
	f.shown = since
	return client.Rollback{Digest: "seen", Undone: []client.AuditChange{{Record: client.Record{Kind: client.AccountRecord, Id: 1}, Field: "host", Before: "evil", After: "good"}}}, nil
}

func (f *fake) RollbackDevice(_ context.Context, _ client.DeviceId, since time.Time, digest string) (client.Rollback, error) {
	if digest != "seen" {
		return client.Rollback{}, client.ErrRollbackChanged
	}
	f.undone <- since
	return client.Rollback{Undone: make([]client.AuditChange, 1)}, nil
}

func (f *fake) SetServerPassword(_ context.Context, password string) error {
	f.password <- password
	return nil
}

func TestRollbackAndPassword(t *testing.T) {
	f := &fake{mock.NewClient(), time.Time{}, make(chan time.Time, 1), make(chan string, 1)}
	p := New(f)
	w := kittest.Window(t, nil, kittest.Page(p))
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == 1 })

	p.rollback(w, p.list.Table().Items())
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.ChooseID(1)) })
	kittest.Click(t, w, kit.ChooseID(1))
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "evil → good") })
	if len(f.undone) != 0 {
		t.Fatal("undone before asking")
	}
	kittest.Click(t, w, kit.ChooseID(0))
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), i18n.T("devices.rollback_done", 1)) })
	if since := <-f.undone; since != f.shown || time.Since(since) < 2*time.Hour || time.Since(since) > 3*time.Hour {
		t.Errorf("undid %v, showed %v", since, f.shown)
	}
	w.DialogDismiss()

	kittest.Click(t, w, PasswordID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, NewID) })
	kittest.Type(t, w, NewID, "correct horse")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), i18n.T("devices.password_differs")) })
	kittest.Type(t, w, AgainID, "correct horse")
	kittest.Click(t, w, crud.SaveID)
	kittest.Pump(t, w, func() bool { return len(f.password) == 1 && !w.DialogIsVisible() })
}
