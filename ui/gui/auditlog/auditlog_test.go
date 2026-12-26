// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
)

// logOf serves n entries, newest first.
func logOf(n int) client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Id: 7, Username: "root", Host: "alpha", Port: 22}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) { return nil, nil },
		ListAuditLogs: func(_ context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
			top := n
			if after > 0 {
				top = int(after) - 1
			}
			var logs []client.AuditLog
			for id := top; id > 0 && len(logs) < limit; id-- {
				logs = append(logs, client.AuditLog{Id: client.AuditLogId(id), Action: "account.deploy",
					Timestamp: time.Date(2026, 12, 1, 0, 0, id, 0, time.UTC),
					Details:   client.AuditLogDetails{{Key: "accountId", Value: "7"}, {Key: "result", Value: "success"}}})
			}
			return logs, nil
		},
	}))
}

func TestLoadsOlderEntries(t *testing.T) {
	p := New(logOf(auditdisplay.Window + 5))
	w := kittest.Window(t, nil, p.View)
	items := func() int { return len(p.list.Table().Items()) }
	kittest.Pump(t, w, func() bool { return items() == auditdisplay.Window })
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	kittest.Click(t, w, OlderID)
	kittest.Pump(t, w, func() bool { return items() == auditdisplay.Window+5 })

	// a reload reaches as far down, and then there is nothing older
	p.Refresh(w)
	kittest.Pump(t, w, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.complete && p.gen == 2 })
	if items() != auditdisplay.Window+5 {
		t.Fatalf("%d entries after the reload", items())
	}
	kittest.Click(t, w, OlderID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "All audit entries are loaded.") })
}

func TestShowsAnEntry(t *testing.T) {
	p := New(logOf(3))
	w := kittest.Window(t, nil, p.View)
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == 3 })
	p.list.Table().Select("2")
	w.TestRender(nil)
	kittest.Click(t, w, DetailsID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, kit.DetailsCloseID) })
	s := kittest.Texts(w)
	for _, want := range []string{"account.deploy", "root@alpha:22", "success", "Outcome"} {
		if !strings.Contains(s, want) {
			t.Errorf("details miss %q:\n%s", want, s)
		}
	}
	kittest.Click(t, w, kit.DetailsCloseID)
	w.TestRender(nil)
	if w.DialogIsVisible() {
		t.Fatal("details still open")
	}
}

func TestFiltersByActivity(t *testing.T) {
	p := New(logOf(2))
	w := kittest.Window(t, nil, p.View)
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == 2 })
	kittest.Click(t, w, ID+"_filter_b") // attention
	w.TestRender(nil)
	if n := len(p.list.Table().Visible()); n != 0 {
		t.Fatalf("%d successful deploys need attention", n)
	}
}
