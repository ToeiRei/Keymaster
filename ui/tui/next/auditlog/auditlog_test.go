// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

// fakeLog serves n entries, newest first, and records the limits asked for.
type fakeLog struct {
	n      int
	limits []int
}

func (f *fakeLog) client() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			return []client.Account{{Id: 7, Username: "root", Host: "alpha", Port: 22}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) { return nil, nil },
		ListAuditLogs: func(_ context.Context, offset, limit int) ([]client.AuditLog, error) {
			f.limits = append(f.limits, limit)
			var logs []client.AuditLog
			for i := offset; i < min(f.n, offset+limit); i++ {
				logs = append(logs, entryAt(f.n-i))
			}
			return logs, nil
		},
	}))
}

func entryAt(id int) client.AuditLog {
	return client.AuditLog{
		client.AuditLogId(id),
		time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(id) * time.Minute),
		"account.deploy",
		client.AuditLogDetails{{"accountId", "7"}, {"result", "error"}},
		client.AuditLogMetadata{"host1", "jannes", "cli"},
	}
}

func start(t *testing.T, f *fakeLog) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	h := kittest.New(t, layout.NewRouter(New(f.client())))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 30})
	h.Settle()
	return h
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func TestShowsLocalTimesAndNames(t *testing.T) {
	h := start(t, &fakeLog{n: 2})
	s := screen(h)
	local := entryAt(2).Timestamp.Local().Format("2006-01-02 15:04")
	for _, want := range []string{local, "jannes", i18n.TAuditAction("account.deploy"), "root@alpha"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q:\n%s", want, s)
		}
	}
}

func TestEntryPopupShowsDetails(t *testing.T) {
	h := start(t, &fakeLog{n: 1})
	h.Press("enter")
	s := screen(h)
	if h.App.Layers() != 1 || !strings.Contains(s, "Action code: account.deploy") || !strings.Contains(s, "result: error") {
		t.Fatalf("no entry popup:\n%s", s)
	}
	h.Press("esc")
	if h.App.Layers() != 0 {
		t.Fatalf("esc should close the entry")
	}
}

func TestLoadOlderUntilComplete(t *testing.T) {
	f := &fakeLog{n: window + 1}
	h := start(t, f)
	h.Press("o")
	h.Settle()
	if !slices.Equal(f.limits, []int{window, 2 * window}) {
		t.Fatalf("limits %v", f.limits)
	}
	h.Press("o")
	h.Settle()
	if len(f.limits) != 2 || !strings.Contains(screen(h), "All audit entries are loaded.") {
		t.Fatalf("limits %v:\n%s", f.limits, screen(h))
	}
}

func TestActivityOptions(t *testing.T) {
	failed := record{entry: entryAt(1)}
	ok := record{entry: client.AuditLog{Action: "account.create", Details: client.AuditLogDetails{{"result", "success"}}}}
	attention := option(client.AuditAttention).Match
	if !attention(failed) || attention(ok) {
		t.Fatalf("attention filter wrong")
	}
	if !option(client.AuditNotable).Match(ok) {
		t.Fatalf("a create is notable")
	}
}
