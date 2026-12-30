// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package devices

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

// fake has one device that changed a host name and rotated a key.
type fake struct {
	client.Client
	shown    time.Time
	undone   time.Time
	password string
}

func (f *fake) ListDevices(context.Context) ([]client.Device, error) {
	return []client.Device{{Id: 4, Name: "phone", Fingerprint: "SHA256:abc", Locked: true, LastAddress: "100.64.0.7"}}, nil
}

func (f *fake) PreviewRollback(_ context.Context, _ client.DeviceId, since time.Time) (client.Rollback, error) {
	f.shown = since
	return client.Rollback{
		Digest:  "seen",
		Undone:  []client.AuditChange{{Record: client.Record{Kind: client.AccountRecord, Id: 1}, Field: "host", Before: "evil", After: "good"}},
		OnHosts: []client.AuditLog{{Action: "account.rotate_key"}},
	}, nil
}

func (f *fake) RollbackDevice(_ context.Context, _ client.DeviceId, since time.Time, digest string) (client.Rollback, error) {
	if digest != "seen" {
		return client.Rollback{}, client.ErrRollbackChanged
	}
	f.undone = since
	return client.Rollback{Undone: make([]client.AuditChange, 1), Accounts: []client.AccountId{1}}, nil
}

func (f *fake) SetServerPassword(_ context.Context, password string) error {
	f.password = password
	return nil
}

func start(t *testing.T) (*fake, *kittest.Harness) {
	i18n.SetLang("en")
	f := &fake{Client: mock.NewClient()}
	h := kittest.New(t, layout.NewRouter(kit.Component(New(f))))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 40})
	h.Settle()
	return f, h
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func TestRollbackShowsWhatItDoesFirst(t *testing.T) {
	f, h := start(t)
	if s := screen(h); !strings.Contains(s, "phone") || !strings.Contains(s, "locked") || !strings.Contains(s, "100.64.0.7") {
		t.Fatalf("list:\n%s", s)
	}
	press(t, h, "Roll back")
	h.Press("ctrl+s")
	h.Await(func() bool { return strings.Contains(screen(h), "evil → good") })
	if s := screen(h); !strings.Contains(s, i18n.T("devices.rollback_hosts")) || !f.undone.IsZero() {
		t.Fatalf("preview (undone %v):\n%s", f.undone, s)
	}
	h.Press("right")
	h.Press("enter")
	h.Await(func() bool { return strings.Contains(screen(h), i18n.T("devices.rollback_deploy", 1)) })
	if ago := time.Since(f.undone); f.undone != f.shown || ago < 2*time.Hour || ago > 3*time.Hour {
		t.Errorf("undid %v, showed %v", f.undone, f.shown)
	}
}

func TestThePasswordIsTypedTwice(t *testing.T) {
	f, h := start(t)
	enter := func(password, again string) {
		press(t, h, "Server password")
		h.Type(password)
		h.Press("tab")
		h.Type(again)
		h.Press("ctrl+s")
	}
	enter("correct horse", "correct hose")
	h.Await(func() bool { return strings.Contains(screen(h), i18n.T("devices.password_differs")) })
	if f.password != "" {
		t.Error("set in spite of a typo")
	}
	h.Press("enter")
	enter("correct horse", "correct horse")
	h.Await(func() bool { return strings.Contains(screen(h), i18n.T("devices.password_set")) })
	if f.password != "correct horse" {
		t.Errorf("set %q", f.password)
	}
}

// press clicks the button called label.
func press(t *testing.T, h *kittest.Harness, label string) {
	t.Helper()
	for y, line := range strings.Split(screen(h), "\n") {
		if x := strings.Index(line, label); x >= 0 {
			h.Click(ansi.StringWidth(line[:x])+1, y)
			return
		}
	}
	t.Fatalf("no button %s:\n%s", label, screen(h))
}
