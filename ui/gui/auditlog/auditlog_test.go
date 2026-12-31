// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package auditlog

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/crud"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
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

func TestTurnsThePage(t *testing.T) {
	var most atomic.Int64
	p := New(counted(logOf(2*pageSize+5), &most))
	w := kittest.Window(t, nil, p.View)
	shows := func(first, last int) func() bool {
		return func() bool { return strings.Contains(kittest.Texts(w), fmt.Sprintf("Entries %d to %d", first, last)) }
	}
	kittest.Pump(t, w, shows(1, pageSize))
	if dups := w.TestDuplicateIDs(); len(dups) > 0 {
		t.Fatalf("duplicate IDs: %v", dups)
	}
	kittest.Click(t, w, OlderID)
	kittest.Pump(t, w, shows(pageSize+1, 2*pageSize))
	kittest.Click(t, w, OlderID)
	kittest.Pump(t, w, shows(2*pageSize+1, 2*pageSize+5))
	if most.Load() > pageSize+1 {
		t.Fatalf("read %d entries for a page of %d", most.Load(), pageSize)
	}

	// it is the last one, and a reload stays there
	if p.turn(w, 3); p.list.Loading() {
		t.Fatal("went past the end of the log")
	}
	p.Refresh(w)
	kittest.Pump(t, w, func() bool { return !p.list.Loading() })
	w.TestRender(nil)
	if !shows(2*pageSize+1, 2*pageSize+5)() {
		t.Fatalf("not on the same page after the reload:\n%s", kittest.Texts(w))
	}
	kittest.Click(t, w, NewerID)
	kittest.Pump(t, w, shows(pageSize+1, 2*pageSize))
	kittest.Click(t, w, NewestID)
	kittest.Pump(t, w, shows(1, pageSize))
}

// counted is cl, which keeps the most entries asked for at once in most.
func counted(cl client.Client, most *atomic.Int64) client.Client {
	return mock.NewClient(mock.WitchBaseClient(cl), mock.WitchOverwrites(mock.ClientOverwrites{
		ListAuditLogs: func(ctx context.Context, after client.AuditLogId, limit int) ([]client.AuditLog, error) {
			most.Store(max(most.Load(), int64(limit)))
			return cl.ListAuditLogs(ctx, after, limit)
		},
	}))
}

func TestSearchReadsTheWholeLog(t *testing.T) {
	p := New(logOf(scanSize + 20))
	w := kittest.Window(t, nil, p.View)
	kittest.Pump(t, w, func() bool { return len(p.list.All()) == pageSize })
	p.turn(w, 1)
	kittest.Pump(t, w, func() bool { return !p.list.Loading() })
	kittest.Type(t, w, crud.SearchID(ID), "alpha")
	kittest.Pump(t, w, func() bool { return p.gen > 2 && !p.list.Loading() })
	w.TestRender(nil)
	if s := kittest.Texts(w); !strings.Contains(s, fmt.Sprintf("Entries 1 to %d", pageSize)) {
		t.Fatalf("a search does not begin at the first page:\n%s", s)
	}
	p.list.Place(w, kit.Place{Filters: map[string][]string{showFilter: {string(client.AuditAttention)}}})
	kittest.Pump(t, w, func() bool {
		return strings.Contains(kittest.Texts(w), "Nothing matches") || len(p.list.All()) == 0 && !p.list.Loading()
	})
	if strings.Contains(kittest.Texts(w), "No entries yet") {
		t.Fatal("a filter without a match looks like an empty log")
	}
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
	w.TestRender(nil)
	kittest.Choose(t, w, crud.FilterID(ID), stage.ChoiceID(crud.ShowID(ID), string(client.AuditAttention))) // attention
	kittest.Pump(t, w, func() bool { return len(p.list.All()) == 0 && !p.list.Loading() })                  // none of them failed
}

func TestPlaceChoosesTheFilter(t *testing.T) {
	p := New(logOf(2))
	w := kittest.Window(t, nil, p.View)
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == 2 })
	p.Place(w, kit.Place{Page: ID, Filters: map[string][]string{"show": {"attention"}}})
	kittest.Pump(t, w, func() bool { return len(p.list.All()) == 0 && !p.list.Loading() })
	p.Place(w, kit.Place{Page: ID, Filters: map[string][]string{"show": {"notable"}}})
	kittest.Pump(t, w, func() bool { return len(p.list.All()) == 2 && !p.list.Loading() })
}

func TestLinksOnlyWhatIsSure(t *testing.T) {
	f := newFormatter([]client.Account{{Id: 7, Username: "root", Host: "alpha", Port: 22}},
		[]client.PublicKey{{Id: 3, Comment: "anna@laptop"}})
	entry := func(action string, kv ...string) record {
		var d client.AuditLogDetails
		for i := 0; i < len(kv); i += 2 {
			d = append(d, client.AuditLogDetail{Key: kv[i], Value: kv[i+1]})
		}
		return f.record(client.AuditLog{Action: action, Details: d})
	}
	for _, tt := range []struct {
		name              string
		r                 record
		account, key, sub string
	}{
		{"same address", entry("account.deploy", "accountId", "7", "connection", "root@alpha:22"), "7", "", "root@alpha"},
		{"moved", entry("account.deploy", "accountId", "7", "connection", "root@old:2222"), "", "", "root@old:2222"},
		{"gone", entry("account.delete", "accountId", "9"), "", "", "9"},
		{"several", entry("account.verify.requested", "accountIds", "7, 9"), "", "", "2 accounts"},
		{"key", entry("public_key.create", "publicKeyId", "3", "comment", "anna@laptop"), "", "3", "anna@laptop"},
		{"other key", entry("public_key.create", "publicKeyId", "3", "comment", "ben@pc"), "", "", "ben@pc"},
	} {
		if tt.r.account != tt.account || tt.r.key != tt.key || tt.r.subject != tt.sub {
			t.Errorf("%s: account %q, key %q, subject %q", tt.name, tt.r.account, tt.r.key, tt.r.subject)
		}
	}
}

func TestDetailsLeadToTheAccount(t *testing.T) {
	p := New(logOf(1))
	var went kit.Place
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		kit.OnGoTo(w, func(_ *gg.Window, pl kit.Place) { went = pl })
		return p.View(w)
	})
	kittest.Pump(t, w, func() bool { return len(p.list.Table().Items()) == 1 })
	p.list.Table().Select("1")
	w.TestRender(nil)
	kittest.Click(t, w, DetailsID)
	kittest.Pump(t, w, func() bool { return kittest.Shown(w, AccountID) })
	if kittest.Shown(w, KeyID) {
		t.Fatal("a link to a key the entry does not name")
	}
	kittest.Click(t, w, AccountID)
	if went.Page != "accounts" || went.Key != "7" {
		t.Fatalf("went to %+v", went)
	}
}

func TestEmptyLogStartsAHost(t *testing.T) {
	p := New(logOf(0))
	var went kit.Place
	w := kittest.Window(t, nil, func(w *gg.Window) gg.View {
		kit.OnGoTo(w, func(_ *gg.Window, pl kit.Place) { went = pl })
		return p.View(w)
	})
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "No entries yet") })
	if p.Actions(w) != nil {
		t.Fatal("reload offered for an empty log")
	}
	kittest.Click(t, w, ConnectID)
	if went.Page != "accounts" || !went.New {
		t.Fatalf("went to %+v", went)
	}
}
