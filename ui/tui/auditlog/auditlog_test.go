// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/auditdisplay"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
)

// fakeLog serves n entries, newest first, and records the windows asked for
// and how often accounts and keys were listed.
type fakeLog struct {
	mu      sync.Mutex
	n       int
	windows []string
	lists   int
	// block holds windows past the first until the load is cancelled
	block bool
}

func (f *fakeLog) add(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n += n
}

func (f *fakeLog) asked() ([]string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.windows), f.lists
}

func (f *fakeLog) client() client.Client {
	return mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		ListAccounts: func(context.Context) ([]client.Account, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.lists++
			return []client.Account{{Id: 7, Username: "root", Host: "alpha", Port: 22}}, nil
		},
		ListPublicKeys: func(context.Context) ([]client.PublicKey, error) { return nil, nil },
		ListAuditLogs: func(ctx context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.windows = append(f.windows, fmt.Sprintf("%d+%d", after, limit))
			if f.block && after > 0 {
				f.mu.Unlock()
				<-ctx.Done()
				f.mu.Lock()
				return nil, ctx.Err()
			}
			top := f.n
			if after > 0 {
				top = int(after) - 1
			}
			var logs []client.AuditLog
			for id := top; id > 0 && len(logs) < limit; id-- {
				logs = append(logs, entryAt(id))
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
		nil,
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
	if h.App.Layers() != 1 || !strings.Contains(s, "Action code  account.deploy") {
		t.Fatalf("no entry popup:\n%s", s)
	}
	for _, want := range []string{"Subject", "account      root@alpha:22 (current)", "Outcome", "result       error", "accountId    7"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q:\n%s", want, s)
		}
	}
	h.Press("esc")
	if h.App.Layers() != 0 {
		t.Fatalf("esc should close the entry")
	}
}

func startList(t *testing.T, f *fakeLog) (*kittest.Harness, *crud.List[record, client.AuditLogId]) {
	t.Helper()
	i18n.SetLang("en")
	l := New(f.client())
	h := kittest.New(t, layout.NewRouter(l))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 30})
	h.Settle()
	return h, l
}

// await settles until the list holds n records; loading many outlasts [kittest.Quiet].
func await(h *kittest.Harness, l *crud.List[record, client.AuditLogId], n int) {
	h.T.Helper()
	h.Await(func() bool { return len(l.Records()) == n })
}

// checkIDs fails unless the records are the ids from down to to, each once.
func checkIDs(t *testing.T, rs []record, from, to int) {
	t.Helper()
	if len(rs) != from-to+1 {
		t.Fatalf("%d records, want %d", len(rs), from-to+1)
	}
	for i, r := range rs {
		if int(r.entry.Id) != from-i {
			t.Fatalf("record %d has id %d, want %d", i, r.entry.Id, from-i)
		}
	}
}

func TestLoadOlderUntilComplete(t *testing.T) {
	f := &fakeLog{n: auditdisplay.Window + 1}
	h, l := startList(t, f)
	h.Press("o")
	await(h, l, auditdisplay.Window+1)
	windows, lists := f.asked()
	if !slices.Equal(windows, []string{"0+500", "2+500"}) || lists != 1 {
		t.Fatalf("windows %v, lists %d", windows, lists)
	}
	checkIDs(t, l.Records(), auditdisplay.Window+1, 1)
	h.Press("o")
	h.Settle()
	if windows, _ := f.asked(); len(windows) != 2 || !strings.Contains(screen(h), "All audit entries are loaded.") {
		t.Fatalf("windows %v:\n%s", windows, screen(h))
	}
}

func TestLoadOlderIgnoresEntriesAddedMeanwhile(t *testing.T) {
	f := &fakeLog{n: 600}
	h, l := startList(t, f)
	checkIDs(t, l.Records(), 600, 101)
	f.add(50)
	h.Press("o")
	await(h, l, 600)
	checkIDs(t, l.Records(), 600, 1)
	if windows, lists := f.asked(); !slices.Equal(windows, []string{"0+500", "101+500"}) || lists != 1 {
		t.Fatalf("windows %v, lists %d", windows, lists)
	}
	// reload loads fresh, down to the oldest entry loaded so far
	h.Press("r")
	await(h, l, 650)
	checkIDs(t, l.Records(), 650, 1)
	if windows, lists := f.asked(); !slices.Equal(windows[2:], []string{"0+500", "151+500"}) || lists != 2 {
		t.Fatalf("reload: windows %v, lists %d", windows, lists)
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

func TestReloadReachesPastManyNewEntries(t *testing.T) {
	f := &fakeLog{n: 600}
	h, l := startList(t, f)
	f.add(600)
	h.Press("o")
	await(h, l, 600)
	checkIDs(t, l.Records(), 600, 1)
	h.Press("r")
	await(h, l, 1200)
	checkIDs(t, l.Records(), 1200, 1)
	if windows, _ := f.asked(); !slices.Equal(windows, []string{"0+500", "101+500", "0+500", "701+500", "201+500"}) {
		t.Fatalf("windows %v", windows)
	}
}

func TestLoadOlderCancelChangesNothing(t *testing.T) {
	f := &fakeLog{n: 600, block: true}
	h, l := startList(t, f)
	h.Press("o")
	if h.App.Layers() != 1 {
		t.Fatalf("no progress popup:\n%s", screen(h))
	}
	h.Press("esc")
	h.Settle()
	if h.App.Layers() != 0 {
		t.Fatalf("popup still open:\n%s", screen(h))
	}
	checkIDs(t, l.Records(), 600, 101)
	// the reload still asks for the first window only
	f.mu.Lock()
	f.block = false
	f.mu.Unlock()
	h.Press("r")
	h.Settle()
	if windows, _ := f.asked(); windows[len(windows)-1] != "0+500" {
		t.Fatalf("windows %v", windows)
	}
}

func TestLoadOlderDropsAWindowOfAnEarlierLoad(t *testing.T) {
	ctx := context.Background()
	f := &fakeLog{n: 600}
	s := &store{cl: f.client()}
	if _, err := s.list(ctx); err != nil {
		t.Fatal(err)
	}
	o := s.older(ctx, s.loaded, *s.format)
	if o.err != nil {
		t.Fatal(o.err)
	}
	if _, err := s.list(ctx); err != nil { // a reload while the window was fetched
		t.Fatal(err)
	}
	if s.applyOlder(1, o) || s.pending != nil || s.reach != 0 {
		t.Fatalf("stale window applied: reach %d, %d pending", s.reach, len(s.pending))
	}
	if !s.applyOlder(2, o) || len(s.pending) != 600 || s.reach != 1 {
		t.Fatalf("current window not applied: reach %d, %d pending", s.reach, len(s.pending))
	}
}

// The popup renders at the width it measured; that must not wrap more.
func TestEntryLinesStableAtMeasuredWidth(t *testing.T) {
	i18n.SetLang("en")
	l := client.AuditLog{1, time.Now(), "account.deploy",
		client.AuditLogDetails{{"result", "ok"}},
		client.AuditLogMetadata{"host1", "jannes", "https://example.com/some/long/referrer"}, nil}
	e := &entry{r: record{l, "", auditdisplay.Sections{Outcome: l.Details}}}
	st := theme.NewStyles(theme.Builtin()[0].Dark)
	first := e.lines(st, 120)
	w := 0
	for _, line := range first {
		w = max(w, ansi.StringWidth(line))
	}
	if second := e.lines(st, w); len(second) != len(first) {
		t.Fatalf("%d lines at width %d, %d when measured:\n%s", len(second), w, len(first), strings.Join(second, "\n"))
	}
}

func TestRowsShowAReadableSummary(t *testing.T) {
	h := start(t, &fakeLog{n: 1})
	h.Send(tea.WindowSizeMsg{Width: 90, Height: 20})
	var row string
	for l := range strings.SplitSeq(screen(h), "\n") {
		if strings.Contains(l, "jannes") {
			row = l
		}
	}
	if !strings.Contains(row, "root@alpha:22 · error") || strings.Contains(row, "=") {
		t.Fatalf("details should read as a summary: %q", row)
	}
	action := i18n.TAuditAction("account.deploy")
	if !strings.Contains(row, action+" root@alpha") {
		t.Fatalf("action should be as wide as its text, details right after: %q", row)
	}
}
